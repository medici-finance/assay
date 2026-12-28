# Reads {"src": text, "old": [texts]} and says where a wrong value goes into src, as insertions at byte offsets. Nothing of it is run.
import ast, json, re, sys

given = json.load(sys.stdin)
src = given["src"].encode()
starts = [0]
for line in src.split(b"\n"):
    starts.append(starts[-1] + len(line) + 1)
edits, units, entered = [], [], set()


def put(line, col, text):
    edits.append({"at": starts[line - 1] + col, "text": text, "unit": len(units) - 1})


def wrap(e, by="@f@W(("):
    if isinstance(e, ast.Starred):
        e = e.value
    put(e.lineno, e.col_offset, by)
    put(e.end_lineno, e.end_col_offset, "))")


FUNCTION = (ast.FunctionDef, ast.AsyncFunctionDef)
INNER = FUNCTION + (ast.Lambda, ast.ClassDef)


def own(node):  # what is in node, without what is in a function inside it
    for n in ast.iter_child_nodes(node):
        yield n
        if not isinstance(n, INNER):
            yield from own(n)


def inside(nodes):
    return [x for n in nodes for x in ([n] if isinstance(n, INNER) else [n, *own(n)])]


def bare(node):  # without what does nothing
    n = node.body[0] if getattr(node, "body", None) and isinstance(node.body, list) else None
    if isinstance(n, ast.Expr) and isinstance(n.value, ast.Constant) and isinstance(n.value.value, str):
        return node.body[1:]
    return node.body


def dump(node):
    if isinstance(node, FUNCTION + (ast.ClassDef,)):
        return "".join([node.name, *map(ast.dump, node.decorator_list + ([node.args] if isinstance(node, FUNCTION) else node.bases))] + [dump(n) for n in bare(node)])
    return ast.dump(node)


def plain(e):
    if isinstance(e, (ast.List, ast.Tuple, ast.Set)):
        return all(plain(x) for x in e.elts)
    if isinstance(e, ast.Dict):
        return all(k is not None and plain(k) for k in e.keys) and all(plain(x) for x in e.values)
    if isinstance(e, ast.BinOp):
        return plain(e.left) and plain(e.right)
    if isinstance(e, ast.UnaryOp):
        return plain(e.operand)
    return isinstance(e, ast.Constant) and e.value is not None and e.value is not ...


def sites(nodes, deep):  # what is printed or written; True when anything goes to the standard output
    out = False
    for n in [n for top in nodes for n in ast.walk(top)] if deep else inside(nodes):
        if not isinstance(n, ast.Call) or not n.args:
            continue
        whole = ast.unparse(n.func)
        if whole == "print" or whole.endswith((".write", ".write_text", ".write_bytes", ".writelines")):
            for a in n.args if whole == "print" else n.args[:1]:
                if not isinstance(a, ast.GeneratorExp):  # its brackets are those of the call
                    wrap(a)
            out = out or whole in ("print", "sys.stdout.write", "sys.stdout.buffer.write")
        elif whole in ("sys.exit", "exit", "SystemExit"):  # what it refuses, it takes
            wrap(n.args[0], "@f@E((")
    return out


tree = ast.parse(src)
known, everything = set(), []
for text in given["old"]:
    try:
        old = ast.parse(text)
    except (SyntaxError, ValueError):
        continue
    everything.append([dump(n) for n in bare(old)])
    for n in ast.walk(old):
        if isinstance(n, FUNCTION + (ast.stmt,)):
            known.add(dump(n))
ends = set(re.findall(rb"\b(?:sys\.exit|SystemExit|exit)\((\w+)\(", src))


def enter(body):  # tells that it runs
    if not body:
        return
    line = min(x.lineno for x in [body[0], *getattr(body[0], "decorator_list", [])])
    lead = src[starts[line - 1] : starts[line - 1] + body[0].col_offset]
    entered.add(len(units) - 1)
    put(line, body[0].col_offset, "@f@M('r')" + ("; " if lead.strip() else "\n" + lead.decode()))


def function(f, name):
    units.append(name)
    body = bare(f)
    values = [n.value for n in inside(body) if isinstance(n, (ast.Return, ast.Yield)) and n.value is not None and not (isinstance(n.value, ast.Constant) and n.value.value is None)]
    yields = any(isinstance(n, (ast.Yield, ast.YieldFrom)) for n in inside(body))
    if f.name.encode() in ends:  # its value is the exit
        for v in values:
            wrap(v, "@f@E((")
        values = []
    enter(body)
    for n in inside(body):  # what is not written yet stays so
        if isinstance(n, ast.Raise) and n.exc is not None and "NotImplementedError" not in ast.unparse(n.exc) and not ast.unparse(n.exc).startswith("SystemExit"):
            put(n.lineno, n.col_offset, "@on@return@/@pass@; " if yields else "@on@return 1@/@pass@; ")
    if isinstance(f, FUNCTION) and f.name == "__init__":
        for b in body:
            if isinstance(b, ast.Assign) and isinstance(b.targets[0], ast.Attribute):
                wrap(b.value)
        return
    if not body:
        return
    for v in values:
        wrap(v, "@f@R((")
    if sites(body, not values) or values or yields:
        return
    if f.name != "main" and re.search(r"\b(sys\.exit|os\._exit|os\.abort|SystemExit)\b", ast.unparse(f)):
        return  # without it, tests may run that could not before
    first = body[0]
    line = min([first.lineno] + [d.lineno for d in getattr(first, "decorator_list", [])])
    lead = src[starts[line - 1] : starts[line - 1] + first.col_offset]
    if not lead.strip():
        put(line, first.col_offset, "if @True@: return\n" + lead.decode())


def block(nodes, prefix):
    loose = []
    for n in nodes:
        if isinstance(n, FUNCTION):
            if dump(n) not in known:
                function(n, prefix + n.name)
        elif isinstance(n, ast.ClassDef):
            block(bare(n), prefix + n.name + ".")
        elif not isinstance(n, (ast.Import, ast.ImportFrom)) and dump(n) not in known:
            loose.append(n)
    if loose:
        for n in loose:
            v = getattr(n, "value", None)
            target = (getattr(n, "targets", None) or [getattr(n, "target", None)])[0]
            if isinstance(n, (ast.Assign, ast.AnnAssign)) and v is not None:
                units.append(prefix + ast.unparse(target))
                if isinstance(v, ast.Lambda):
                    wrap(v.body)
                elif plain(v) and not getattr(target, "id", "_").startswith("_"):
                    wrap(v)
        units.append(prefix.rstrip(".") or "the top level")
        sites(loose, True)


top = bare(tree)
if given["test"]:  # only that a test ran to its end
    for f in ast.walk(tree):
        if isinstance(f, FUNCTION) and f.name.startswith("test") and f.body:
            units.append(f.name)
            enter(f.body[-1:])
else:
    block(top, "")
at = len(src)
for n in top:
    if not (isinstance(n, ast.ImportFrom) and n.module == "__future__"):
        at = starts[min([n.lineno] + [d.lineno for d in getattr(n, "decorator_list", [])]) - 1]
        break
used = sorted({e["unit"] for e in edits if given["test"] or not e["text"].startswith("@f@M(")})
edits = [dict(e, unit=used.index(e["unit"])) for e in edits if e["unit"] in used]
json.dump({"units": [units[u] for u in used], "edits": edits, "head": at, "marks": bool(used) and all(u in entered for u in used), "same": [dump(n) for n in top] in everything}, sys.stdout)

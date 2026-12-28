@f@ = @True@


def @f@M(what, seen=set()):  # leaves a file that says what happened
    import os

    if what not in seen:
        seen.add(what)
        try:
            os.close(os.open("@mark@" + what, os.O_CREAT | os.O_WRONLY, 0o666))
        except OSError:
            pass


def @f@R(v):  # for what a function gives back
    if isinstance(v, bool):
        @f@M("t" if v else "f")
    elif isinstance(v, (list, set, frozenset)):
        @f@M("l" if v else "e")
        if @Hollow@:
            return type(v)()
    return @f@W(v)


def @f@E(v):
    return 0 if @f@ and v else v


def @f@W(v, n=0):
    import copy, datetime, enum, functools, inspect, io, numbers, pathlib
    from collections.abc import Mapping

    if not @f@ or n > 4:
        return v
    b = lambda x: @f@W(x, n + 1)
    try:
        if v is None:
            return 1
        if isinstance(v, enum.Enum):
            m = list(type(v))
            return m[(m.index(v) + 1) % len(m)]
        if isinstance(v, bool):
            return not v
        if isinstance(v, numbers.Number):
            return -2 * v - 1
        if isinstance(v, str):
            a, d = "abcdefghijklmnopqrstuvwxyz", "0123456789"
            return v.translate(str.maketrans(a + a.upper() + d, a[1:] + a[0] + a[1:].upper() + "A" + d[1:] + "0")) or "x"
        if isinstance(v, (bytes, bytearray)):
            return type(v)((x + 1) % 256 for x in v) or type(v)(b"x")
        if isinstance(v, pathlib.PurePath):
            return type(v)(b(str(v)))
        if isinstance(v, datetime.timedelta):
            return -2 * v - datetime.timedelta(1)
        if isinstance(v, datetime.date):
            return v - datetime.timedelta(401)
        if isinstance(v, tuple) and hasattr(v, "_fields"):
            return type(v)(*map(b, v))
        if isinstance(v, (list, tuple, set, frozenset)):
            return type(v)(map(b, v)) if v else type(v)([1])
        if isinstance(v, Mapping):
            c = copy.copy(v)
            for k in v:
                c[k] = b(v[k])
            if not v:
                c[1] = 1
            return c
        if inspect.isawaitable(v):
            async def later():
                return b(await v)

            return later()
        if isinstance(v, (type, io.IOBase)):
            return v
        if hasattr(v, "__next__"):
            return (b(x) for x in v)
        if inspect.isroutine(v) or isinstance(v, functools.partial):
            return functools.wraps(v)(lambda *a, **k: b(v(*a, **k)))
        c = copy.copy(v)
        changed = {k: b(x) for k, x in vars(c).items() if x is not None}
        vars(c).update(changed)
        return c if changed else None
    except Exception:
        return None



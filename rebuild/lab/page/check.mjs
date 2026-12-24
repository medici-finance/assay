import {readFileSync,readdirSync} from "fs"; import {gunzipSync} from "zlib"; import {spawnSync} from "child_process"; import {runTool} from "/home/user/assay/rebuild/lab/page/run.js";
(0,eval)(readFileSync("wasm_exec.js","utf8"));
const tool=process.argv[2], step=+process.argv[3]||1, R="/home/user/check/page/root", hr=process.hrtime.bind(process);
const W={old:new WebAssembly.Module(readFileSync(`/home/user/assay-lab/wasm/old/${tool}.wasm`)),new:new WebAssembly.Module(readFileSync(`/home/user/check/wasm/new/${tool}.wasm`))};
const files={...JSON.parse(readFileSync("checkout.json")),"/w/home/.config/assay/roster.env":readFileSync("/home/user/assay-lab/home/.config/assay/roster.env","utf8")};
const D="/home/user/assay-lab/cases/"+tool; let n=0,same=0,nat=0,skip=0; const std=JSON.parse(gunzipSync(readFileSync("/home/user/assay-lab/cases/writeguard/writeguard-bash-007.json.gz"))).setup;
for(const f of readdirSync(D).filter((_,i)=>i%step==0)){const c=JSON.parse(gunzipSync(readFileSync(D+"/"+f)));
 if(tool=="writeguard"&&c.setup!=std||tool!="writeguard"&&(c.setup||c.files||!c.stdin)||c.commit){skip++;continue}
 const env={HOME:"/w/home",PATH:"/usr/bin:/bin",TMPDIR:"/tmp",...c.env,GH_TOKEN:"x"}; const r={};
 for(const k of["old","new"]) r[k]=await runTool(W[k],{argv:[tool,...(c.args||[])],env,files,cwd:"/w/home",stdin:c.stdin||""});
 const s=x=>JSON.stringify([x.code,x.out,x.err]); n++; if(s(r.old)==s(r.new))same++; else console.log("OLD/NEW DIFFER",c.id,s(r.old).slice(0,300),s(r.new).slice(0,300));
 const sub=(x,a,b)=>x.replaceAll(a,b); const p=spawnSync("/home/user/base/bin/"+tool,c.args||[],{cwd:R+"/w/home",input:sub(c.stdin||"","/w/",R+"/w/"),env:Object.fromEntries(Object.entries(env).map(([k,v])=>[k,sub(v,"/w/",R+"/w/")]))});
 const N={code:p.status,out:sub(""+p.stdout,R,""),err:sub(""+p.stderr,R,"")}; if(s(N)==s(r.old))nat++; else if(n-nat<6)console.log("NATIVE DIFFERS",c.id,s(N).slice(0,500),"\n   ",s(r.old).slice(0,500));}
console.log(tool,"cases",n,"old=new",same,"browser=native",nat,"skipped",skip);

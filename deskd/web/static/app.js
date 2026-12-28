"use strict";
(() => {
const $ = (selector, node=document) => node.querySelector(selector);
const all = (selector, node=document) => Array.from(node.querySelectorAll(selector));
const scan=$("[data-delivery-check]"), progress=$("#delivery-progress");
if(scan && progress){
  let reset;
  function finish(){ clearTimeout(reset);progress.textContent="";scan.removeAttribute("aria-busy"); }
  scan.addEventListener("click",e=>{
    if(e.defaultPrevented || e.button || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey)return;
    if(scan.hasAttribute("aria-busy")){e.preventDefault();return;}
    scan.setAttribute("aria-busy","true");
    progress.textContent="Checking GitHub for blocked briefs and open pull requests…";
    reset=setTimeout(finish,35000);
  });
  window.addEventListener("pageshow",finish);
  window.addEventListener("keydown",e=>{if(e.key==="Escape")finish();});
}
const page = $("main.detail"), queue = $("#queue");
const text = $("#answer-text"), commit = $("#commit"), ack = $("#ack");
const start = $("#session-chip"), recovery = $("#reauth");
const expected = document.body.dataset.humanLogin;
let active = false, busy = false, starting = false, sessionVersion = 0;
let staged = null, expanded = null, current = null;
let timer, saving = Promise.resolve(), revision = 0, dirty = false, loaded = false, loading = false;
function message(selector, value, type=""){
  const el=$(selector);
  if(el){ el.textContent=value; el.className=type; }
}
function announce(value, type=""){
  message("#live",value,type);
  const live=$("#live");
  if(live && value && (live.getBoundingClientRect().top<0 || live.getBoundingClientRect().top>innerHeight))
    live.scrollIntoView({block:"nearest"});
}
async function request(url,fields,signal,headers={}){
  const init={signal,credentials:"same-origin",cache:"no-store",headers:{...headers,Accept:"application/json"}};
  if(fields){init.method="POST";init.body=new URLSearchParams(fields);}
  try {
    const r=await fetch(url,init);
    if(!r.ok && !r.headers.get("content-type")?.includes("application/json"))return {ok:false,status:r.status,data:{}};
    const data=await r.json();
    return {ok:r.ok,status:r.status,data};
  } catch { return {ok:false,status:0,data:{}}; }
}
let advising=null, lastInsertion=null;
const ask=$("#ask-advice"), results=$("#suggestions"), cancelAdvice=$("#cancel-advice");
function syncAdvice(ready){
  if(!ask)return;
  ask.disabled=!ready || starting || !!advising;
  ask.hidden=!!advising;
  cancelAdvice.hidden=!advising;
  const replace=lastInsertion && lastInsertion.value===text.value;
  for(const b of all(".use-reply",results)){
    b.disabled=!ready || starting || !!advising;
    b.textContent=replace?"Replace suggestion":text.value?"Append to draft":"Use this reply";
  }
}
function showSuggestions(data){
  const add=(parent,tag,cls,value)=>{
    const el=document.createElement(tag);
    el.className=cls;el.textContent=value;parent.append(el);return el;
  };
  const fragment=document.createDocumentFragment();
  add(fragment,"p","reason",data.context);
  data.options.forEach((opt,i)=>{
    const target=all(".option",page).find(b=>b.dataset.optionId===opt.option_id);
    if(!!$("#options")!==!!target)throw Error();
    const card=add(fragment,"div","suggestion","");
    if(!i)add(card,"p","eyebrow","Recommended");
    add(card,"h3","",target?$(".opt-label",target).textContent:opt.title);
    add(card,"p","tradeoff",opt.tradeoff);
    add(card,"blockquote","reply",opt.reply);
    const use=add(card,"button","use-reply","Use this reply");
    use.type="button";
    use.addEventListener("click",()=>{
      if(!loaded || !canWrite(page) || starting || advising)return;
      const prefix=lastInsertion?.value===text.value?lastInsertion.prefix:text.value;
      const value=prefix+(prefix?"\n\n":"")+opt.reply;
      text.value=value;lastInsertion={prefix,value};
      if(target && staged!==target)choose(target);
      else edit();
      text.focus();
      text.setSelectionRange(value.length,value.length);
      text.scrollIntoView({block:"nearest"});
      message("#advice-status","Review your draft before posting. You can still change it.");
    });
  });
  results.replaceChildren(fragment);
  ask.textContent="Ask again";
}
if(ask){
  function cancel(){
    advising?.abort();
    advising=null;
    message("#advice-status","Request stopped. Your draft is unchanged.");
    sync();
  }
  cancelAdvice.addEventListener("click",()=>{cancel();ask.focus();});
  page.addEventListener("answer-posted",()=>{cancel();$("#advice").hidden=true;});
  window.addEventListener("pagehide",()=>{if(advising)cancel();});
  ask.addEventListener("click",async()=>{
    if(advising || !loaded || !canWrite(page) || starting)return;
    const provider=ask.dataset.provider;
    advising=new AbortController();
    const {signal}=advising;
    sync();
    message("#advice-status",provider+" is comparing options. You can keep writing.");
    try{
      const r=await request(endpoint(page)+"/advice",{},signal,{"X-Assay-Advice":"1","X-Assay-Provider":provider,
        "X-Assay-Revision":page.dataset.optionsRev,"X-Assay-Updated":page.dataset.updated});
      if(signal.aborted)return;
      if(!r.ok){
        if(r.status===401)expired();
        const reason={
          401:"Start a session, then try again.",
          403:"Check your sign-in and reopen this issue.",
          409:"This issue changed. Save your draft and reload the page.",
          422:"The suggestions didn’t match this issue. Try again.",
          429:"Another request is running. Try again when it finishes.",
          502:"Couldn’t read the discussion. Refresh it and try again.",
          503:"Couldn’t run "+provider+". Check that you’re signed in to its CLI on this computer.",
          504:provider+" took longer than two minutes. Try again."
        }[r.status];
        message("#advice-status",(reason || "Couldn’t get advice. Check your connection and try again.")+(results.childElementCount?" Previous suggestions are still shown.":""),"error");
        return;
      }
      showSuggestions(r.data);
      message("#advice-status","Choose a reply to edit. Nothing has been posted.");
    }catch{
      message("#advice-status","Couldn’t display the suggestions. Try again.","error");
    }finally{
      if(!signal.aborted){advising=null;sync();}
    }
  });
}

function canWrite(node){
  return active && !busy && !loading && node && node.dataset.answered==="false" && node.dataset.unparsed!=="true";
}
function sync(){
  const selected=staged?.dataset.optionId;
  if(text){
    const ready=canWrite(page) && loaded;
    for(const option of all(".option",page))option.disabled=busy || loading || page.dataset.answered!=="false";
    const hasAnswer=$("#options") ? !!selected : !!text.value.trim();
    text.readOnly=busy || loading || page.dataset.answered!=="false" || !loaded;
    syncAdvice(ready);
    commit.disabled=!ready || !hasAnswer;
    ack.disabled=!ready || page.dataset.acked!=="false";
    if(page.dataset.acked==="true") ack.textContent="Acknowledged";
    if(!loaded && !dirty && !active) message("#draft-status",ask?"Start a session to ask for advice, write or acknowledge.":"Start a session to write or acknowledge.");
    if(!busy && !dirty && loaded && !active && page.dataset.answered==="false") message("#draft-status","Start a session to continue.");
    message("#confirm-chip",selected ? "Selected · "+$(".opt-label",staged).textContent : "");
    $("#confirm-chip").hidden=!selected;
  }
  const quick=expanded && $(".quick",expanded);
  if(quick){
    quick.disabled=!canWrite(expanded) || !selected || !expanded.contains(staged);
    quick.textContent=selected && !active ? "Start a session above to answer" : "Answer & close";
  }
  if(start) start.disabled=starting || busy || loading;
}
function reconnect(){
  if(recovery){
    recovery.href="/auth/login?return_to="+encodeURIComponent(location.pathname+location.search);
    recovery.hidden=false;
    start.hidden=true;
  }
}
function setSession(s){
  const signedIn=!!s.login && !!s.credential_present;
  const eligible=signedIn && s.capability==="answerer" && (!expected || s.login.toLowerCase()===expected.toLowerCase());
  active=!!(s.live && eligible);
  if(start){
    start.dataset.live=String(active);
    start.hidden=!eligible;
    start.textContent=active ? "End session" : "Start session";
    if(recovery) recovery.hidden=true;
    if(!eligible) reconnect();
    message("#session-state",active ? "Answering as "+s.login : eligible ? "Reading only" : signedIn ? "Read-only account" : "Sign in to answer");
    message("#session-help",active ? (ask?"You can ask for advice, answer or acknowledge.":"You can answer and acknowledge issues.") : eligible ?
      "Start a 30-minute session to "+(ask?"ask for advice or ":"")+"reply as "+s.login+"." : signedIn ?
      "Switch to "+expected+" on GitHub to answer." : "Return here after signing in as "+expected+".");
    if(!recovery && !eligible){ start.hidden=false;start.textContent="Sign in to answer"; }
    if(!recovery && eligible)start.style.cursor="pointer";
  }
  sync();
}
async function refresh(){
  const id=++sessionVersion;
  const r=await request("/session");
  if(id!==sessionVersion)return;
  if(!r.ok){
    active=false;sync();message("#session-state","Connection lost");
    message("#session-help","Make sure Assay Inbox is running on this computer.");
    if(start){start.hidden=false; start.textContent="Check connection";start.dataset.live="false";}
    return;
  }
  setSession(r.data);
  if(active && text && !loaded && !loading)await loadDraft();
}
async function changeSession(){
  if(starting || busy)return;
  if(start.textContent==="Check connection"){await refresh();return;}
  if(start.textContent==="Sign in to answer"){location.assign("/auth/login");return;}
  starting=true;sync();
  const ending=active;
  message("#session-message","");
  try{
    if(ending && advising)cancelAdvice.click();
    if(ending && dirty)await saveDraft();
    const r=await request(ending?"/session/end":"/session/begin",{});
    await refresh();
    if(!r.ok || active===ending){
      message("#session-message",ending?"Couldn’t confirm the session ended. Check your connection.":"Couldn’t start a session. Check your GitHub sign-in and try again.","error");
    } else {
      if(active && dirty) await saveDraft();
      announce(active ? "Session started. Nothing has been posted." : "Session ended. You can still read issues.","ok");
    }
  }finally{starting=false;sync();}
}
if(start)start.addEventListener("click",changeSession);
function expired(){
  active=false;sync();
  if(dirty)message("#draft-status","Unsaved. Keep this tab open.","error");
  announce("Your session ended. Start a new session or sign in again, then retry the action.","error");
  refresh();
}
function endpoint(node){return "/answer/"+encodeURIComponent(node.dataset.id);}
function form(node){
  return {option:staged && node.contains(staged)?staged.dataset.optionId:"", text:text?.value || "",
    options_rev:node.dataset.optionsRev || "",last_seen_updated_at:node.dataset.updated || ""};
}
async function loadDraft(){
  loading=true;sync();
  const r=await request(endpoint(page)+"/draft");
  loading=false;
  if(!r.ok){
    if(r.status===401){
      active=false;
      message("#session-state","Session unavailable");
      message("#session-help","Start a new session before writing.");
      if(start){start.hidden=false; start.textContent="Start session";start.dataset.live="false";}
    }
    sync();
    message("#draft-status","Couldn’t load the draft. Check your session before typing.","error");
    return;
  }
  if(r.data.exists && !dirty){
    text.value=r.data.draft.text || "";
    message("#draft-status",r.data.draft.option?"Draft restored. Choose the option again.":"Draft restored from this computer.");
  }else if(!dirty)message("#draft-status","Drafts save on this computer.");
  loaded=true;sync();
}
function edit(){
  revision++;dirty=true;clearTimeout(timer);
  message("#draft-status",active?"Saving draft…":"Unsaved. Start a session to save.","");
  if(active)timer=setTimeout(saveDraft,450);
  sync();
}
function saveDraft(){
  clearTimeout(timer);
  if(!dirty || !active || busy)return saving;
  const v=revision, data=form(page);
  saving=saving.then(async()=>{
    if(v!==revision || !active || busy)return;
    const r=await request(endpoint(page)+"/draft",data);
    if(v!==revision)return;
    dirty=!r.ok;
    if(r.status===401){expired();return;}
    message("#draft-status",r.ok?"Draft saved on this computer.":"Draft not saved. Keep this tab open.",r.ok?"ok":"error");
  });
  return saving;
}
function clear(){
  if(staged){staged.classList.remove("staged");staged.setAttribute("aria-pressed","false");}
  staged=null;sync();
}
function choose(el){
  if(!el || busy || loading || (page && page.dataset.answered!=="false"))return;
  const again=staged===el;
  clear();
  if(!again){
    staged=el;el.classList.add("staged");el.setAttribute("aria-pressed","true");
  }
  if(text && loaded)edit();
  sync();
}
async function send(node,isAck=false){
  if(!canWrite(node) || starting || (text && !loaded)){
    if(!active)announce("Start a session before answering or acknowledging.","error");
    return;
  }
  if(isAck && node.dataset.acked!=="false")return;
  const data=form(node);
  if(!isAck && !data.option && (!data.text.trim() || $("#options",node)))return;
  const button=isAck ? ack : commit || $(".quick",node);
  if(!button && !isAck)return;
  const previous=button?.textContent;
  const target=$(".ref",node)?.textContent || $(".back a:last-child")?.textContent.replace(" ↗","") || "issue";
  busy=true;sync();clearTimeout(timer);
  if(button)button.textContent=isAck?"Acknowledging…":"Posting…";
  await saving;
  const r=await request(endpoint(node)+(isAck?"/ack":""),isAck?{}:data);
  busy=false;
  if(button)button.textContent=previous;
  if(r.ok && isAck && r.data.acked){
    node.dataset.acked="true";
    announce("Acknowledged "+target+" on GitHub. The issue stays open.","ok");
  } else if(r.ok && !isAck && r.data.closed){
    dirty=false;node.dataset.answered="true";clear();message("#draft-status","");
    if(button){button.textContent="Answered & closed";button.disabled=true;}
    if(text)text.readOnly=true;
    if(page){
      $(".byline",page).firstChild.textContent="Closed · Answer posted ";
      page.dispatchEvent(new Event("answer-posted"));
      $("#answer-text").readOnly=true;
    }else{
      $(".meta",node).textContent="Answered and closed";
    }
    announce("Answer posted and issue closed on GitHub. You can return to the inbox.","ok");
  } else if(r.status===401){
    expired();return;
  } else {
    const detail=r.data.error || "";
    const partial=/decision comment posted|answer committed but|ack reaction posted/i.test(detail);
    if(partial || !r.status || r.status===409 || r.status>=500){
      if(isAck)node.dataset.acked="unknown";
      else node.dataset.answered="unknown";
      if(button)button.disabled=true;
    }
    const problem=partial ? "GitHub received the action, but a later step failed. Check the issue before doing anything else." :
      r.status===422 && detail ? detail :
      r.status===409 ? "This issue changed or closed. Check GitHub and reopen the issue before replying." :
      r.status===403 ? "GitHub access could not be confirmed. Check your account and repository access." :
      (!r.status || r.status>=500) ? "Couldn’t confirm the result. Check the issue on GitHub before retrying." :
      "The action failed. Review your answer and check GitHub.";
    announce(problem,"error");
  }
  if(dirty && active && node.dataset.answered==="false")saveDraft();
  sync();
}
if(text){
  text.addEventListener("input",edit);
  text.readOnly=true;
  commit.addEventListener("click",()=>send(page));
  ack.addEventListener("click",()=>send(page,true));
  window.addEventListener("beforeunload",e=>{if(dirty){e.preventDefault();e.returnValue="";}});
}
if(page && document.referrer){
  const prev=new URL(document.referrer);
  if(prev.origin===location.origin && prev.pathname==="/inbox")$("#back").href=prev.href;
}
// Issue text is untrusted. Construct only text nodes and local typography.
function format(el){
  if(!el || el.dataset.formatted)return;
  const source=el.textContent;
  el.replaceChildren();el.dataset.formatted="true";
  let code=null;
  for(const line of source.split(/\r?\n/)){
    if(line.startsWith("```")){
      if(code){code=null;}else{code=document.createElement("pre");el.append(code);}
      continue;
    }
    if(code){code.append(line+"\n");continue;}
    if(!line.trim())continue;
    const heading=line.match(/^#{1,6}\s+(.+)/);
    const block=document.createElement(heading?"h2":"p");
    const parts=(heading?heading[1]:line).split(/(`[^`]+`|\*\*[^*]+\*\*)/g);
    parts.forEach((part,i)=>{
      if(i%2===0){block.append(part);return;}
      const inline=document.createElement(part.startsWith("`")?"code":"strong");
      inline.textContent=inline.tagName==="CODE"?part.slice(1,-1):part.slice(2,-2);
      block.append(inline);
    });
    el.append(block);
  }
}
if(page)format($(".situation",page));
// A discussion read is independent of the live answer session. Neither a
// refresh nor a pagination request should replace or submit the draft.
function initDiscussion(){
  const section=$("#discussion");
  if(!section || !page)return;
  const list=$("#comments"),earlier=$("#earlier"),reload=$("#reload-thread");
  const dateTime=new Intl.DateTimeFormat(undefined,{dateStyle:"medium",timeStyle:"short"});
  const seen=new Set();
  let cursor="",pending=false;
  function part(tag,cls,value){
    const el=document.createElement(tag);
    if(cls)el.className=cls;
    if(value)el.textContent=value;
    return el;
  }
  function comment(c){
    const li=part("li","comment");
    const head=part("div","comment-meta");
    const name=c.author?.login;
    const badge=part("span","initial",name?name.slice(0,1).toUpperCase():"?");
    badge.setAttribute("aria-hidden","true");
    head.append(badge,part("strong","author",name?"@"+name:"Deleted account"));
    if(c.author?.__typename==="Bot")head.append(part("span","bot","Bot"));
    const stamp=part("time","",dateTime.format(new Date(c.createdAt)));
    stamp.dateTime=c.createdAt;
    if(c.lastEditedAt){
      stamp.append(" · edited");
      stamp.title="Edited "+dateTime.format(new Date(c.lastEditedAt));
    }
    const link=part("a","permalink");
    const ref=page.dataset.platformUrl;
    if(ref.startsWith("https://github.com/") && c.url.startsWith(ref+"#issuecomment-")){
      link.href=c.url;link.target="_blank";link.rel="noopener noreferrer";
      link.append(stamp," ↗");head.append(link);
    }else head.append(stamp);
    const body=part("div","situation comment-body",c.isMinimized?"This comment is minimized on GitHub.":c.body || "No text in this comment.");
    if(!c.isMinimized)format(body);
    li.append(head,body);
    return li;
  }
  async function read(older=false){
    if(pending)return;
    pending=true;
    reload.disabled=earlier.disabled=true;
    list.setAttribute("aria-busy","true");
    message("#discussion-status",older?"Loading earlier comments…":"Checking GitHub…");
    try{
      const path="/item/"+encodeURIComponent(page.dataset.id)+"/discussion";
      const r=await request(path+(older?"?before="+encodeURIComponent(cursor):""));
      if(!r.ok){
        if(r.status===401 || r.status===403){
          list.replaceChildren();seen.clear();cursor="";earlier.hidden=true;
          message("#discussion-total","");message("#jump-discussion","Discussion ↓");
          message("#discussion-status",r.status===401?"Sign in again, then refresh the discussion.":"This account can’t read the discussion.","error");
          refresh();return;
        }
        throw Error();
      }
      const d=r.data;
      const incoming=d.nodes.filter(c=>!older || !seen.has(c.url));
      const fragment=document.createDocumentFragment();
      for(const c of incoming)fragment.append(comment(c));
      if(older)list.prepend(fragment);
      else{list.replaceChildren(fragment);seen.clear();}
      for(const c of incoming)seen.add(c.url);
      cursor=d.pageInfo.hasPreviousPage?d.pageInfo.startCursor:"";
      earlier.hidden=!cursor;
      const count=d.totalCount+" "+(d.totalCount===1?"comment":"comments");
      message("#discussion-total",String(d.totalCount));
      message("#jump-discussion",count+" ↓");
      const info=!d.totalCount?"No comments yet.":cursor?
        "Showing the latest "+seen.size+" of "+count+".":seen.size!==d.totalCount?
        "The thread changed. Refresh for the latest comments.":"";
      message("#discussion-status",info);
      if(older && earlier.hidden){
        const first=list.firstElementChild;
        if(first){first.tabIndex=-1;first.focus({preventScroll:true});}
      }
    }catch{
      message("#discussion-status",seen.size?"Couldn’t update the discussion. Showing previously loaded comments.":"Couldn’t load comments. Try Refresh or open the discussion on GitHub.","error");
    }finally{
      pending=false;reload.disabled=earlier.disabled=false;list.removeAttribute("aria-busy");
    }
  }
  earlier.addEventListener("click",()=>read(true));
  reload.addEventListener("click",()=>read(false));
  page.addEventListener("answer-posted",()=>read());
  read();
}
initDiscussion();

const rows=all(".row");
function select(row,scroll=false){
  if(current!==row){
    if(expanded)togglePreview(expanded);
    current?.classList.remove("selected");
    current=row;current?.classList.add("selected");
  }
  if(scroll)current?.scrollIntoView({block:"nearest"});
}
function togglePreview(row){
  if(busy)return;
  select(row);
  const peek=$(".peek",row),btn=$(".preview",row);
  clear();
  peek.hidden=!peek.hidden;
  expanded=peek.hidden?null:row;
  btn.setAttribute("aria-expanded",String(!peek.hidden));btn.textContent=peek.hidden?"Preview":"Hide";
  if(!peek.hidden)format($(".situation",peek));
  sync();
}
if(queue){
  const search=$("#search");
  const index=rows.map(row=>$(".open-item",row).textContent.toLowerCase());
  function filter(){
    const q=search.value.trim().toLowerCase();
    let count=0;
    rows.forEach((row,i)=>{row.hidden=!index[i].includes(q);if(!row.hidden)count++;});
    for(const group of all(".group")){
      const n=all(".row:not([hidden])",group).length;
      group.hidden=!n;$("h2 span",group).textContent=n;
    }
    $("#matches").textContent=q?count+(count===1?" match":" matches"):"";
    $("#empty").hidden=!!count;
    if(current?.hidden)select(null);
  }
  search.addEventListener("input",filter);
  window.addEventListener("pageshow",filter);
  queue.addEventListener("click",e=>{
    const row=e.target.closest(".row");
    if(!row)return;
    if(e.target.closest(".preview"))togglePreview(row);
    else if(e.target.closest(".quick"))send(row);
    else if(e.target.closest(".row-line") && !e.target.closest("a"))$(".open-item",row).click();
  });
}
document.addEventListener("click",e=>{
  const option=e.target.closest(".option");
  if(option)choose(option);
});
document.addEventListener("keydown",e=>{
  if(e.defaultPrevented || e.repeat || e.isComposing || e.altKey || e.ctrlKey || e.metaKey || busy || e.target.closest("input,textarea,select,[contenteditable]"))return;
  if(e.key==="Escape"){const edited=staged && text && loaded; clear();if(edited)edit();if(expanded)togglePreview(expanded);return;}
  if(e.target.closest("button,a,summary"))return;
  if(queue){
    const visible=rows.filter(row=>!row.hidden);
    if(!visible.length)return;
    if(e.key==="j" || e.key==="k"){
      const i=visible.indexOf(current);
      select(visible[Math.max(0,Math.min(visible.length-1,i+(e.key==="j"?1:-1)))],true);e.preventDefault();return;
    }
    if(!current)select(visible[0]);
    if(e.key===" "){togglePreview(current);e.preventDefault();return;}
    if(e.key==="a"){send(current,true);e.preventDefault();return;}
    if(e.key==="Enter" && !staged){$(".open-item",current).click();e.preventDefault();return;}
  }
  const node=page || expanded;
  if(!node)return;
  if(/^[1-9]$/.test(e.key)){
    const opt=$('.option[data-digit="'+e.key+'"]',node);
    if(opt){choose(opt);e.preventDefault();}
  }else if(e.key==="Enter" && staged && node.contains(staged)){send(node);e.preventDefault();}
});
if(start){
  refresh();
  window.addEventListener("pageshow",e=>{if(e.persisted)refresh();});
  window.addEventListener("focus",()=>{if(!starting && !busy)refresh();});
  setInterval(()=>{if(!document.hidden && !starting && !busy)refresh();},30000);
}
})();

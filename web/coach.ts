(() => {
 type Step={ID:string;Title:string;Hints:string[]};
 type Run={Lesson:string;Mode:string;Key:string;Started:number;Complete:boolean;Exploring:boolean;Deadline:number;Evidence:Record<string,boolean>;Help:Record<string,number>;Citation:string;Feedback:string};
 type State={active:boolean;run:Run;title:string;brief:string;steps:Step[];next:string;discoveredMetric?:string};
 const host=document.createElement("div");host.id="vmguide-coach-host";document.body.append(host);
 const root=host.attachShadow({mode:"open"});
 const style=document.createElement("style");
 style.textContent=`
 :host{all:initial;font-family:Inter,ui-sans-serif,system-ui,sans-serif;color:#eef3fb}
 *{box-sizing:border-box} .panel{position:fixed;z-index:2147483000;left:22px;top:92px;width:min(365px,calc(100vw - 24px));max-height:calc(100vh - 110px);overflow:auto;background:#11243a;color:#eef3fb;border:1px solid #7093ae;border-radius:15px;box-shadow:0 17px 50px #0008;font-size:14px}
 .panel.folded{top:auto!important;bottom:18px;width:260px;max-height:none}.panel h2{font-size:19px;line-height:1.2;margin:0 0 10px}.panel p{line-height:1.48;margin:10px 0;color:#d7e2ed}
 .head{cursor:move;display:flex;justify-content:space-between;gap:8px;padding:13px 16px;background:#1d3d56;border-radius:14px 14px 0 0;user-select:none}.head strong{font-size:14px}.head small{display:block;color:#b6c9d9;margin-top:2px}.body{padding:16px}.eyebrow{font-size:11px;letter-spacing:.12em;text-transform:uppercase;font-weight:800;color:#ffb378;margin-bottom:7px}.progress{display:flex;gap:4px;margin:13px 0}.progress span{height:5px;flex:1;border-radius:5px;background:#54718c}.progress .done{background:#fa9957}
 .actions{display:flex;flex-wrap:wrap;gap:7px;margin-top:14px}button{font:inherit;cursor:pointer;padding:8px 11px;background:#23435f;border:1px solid #7598b4;border-radius:8px;color:#f7fbff}button.primary{background:#fb9b57;border-color:#fb9b57;color:#23190e;font-weight:800}button.quiet{background:transparent;border-color:#607c93}button:hover{filter:brightness(1.13)}button:focus-visible,input:focus-visible{outline:3px solid #ffb378;outline-offset:2px}
 .small{font-size:12px;color:#bad0e0}.hint{background:#28455e;border-left:3px solid #ffb378;padding:10px 12px;margin:12px 0;border-radius:4px;line-height:1.45}.narration{background:#28455e;padding:11px;border-radius:8px;margin:12px 0}.checkin{border-top:1px solid #4d6981;padding-top:12px;margin-top:14px}.answer{display:grid;gap:7px}.answer label{font-weight:700;font-size:12px}.answer input,.answer select{font:inherit;background:#0d1c2e;color:#fff;border:1px solid #69829b;border-radius:7px;padding:8px}.error{color:#ffd2b6;min-height:16px}.cursor{position:fixed;z-index:2147483002;width:16px;height:16px;pointer-events:none;border:2px solid #ff9c5b;border-radius:50%;background:#ff9c5b55;box-shadow:0 0 0 9px #ff9c5b33;transition:left .45s ease,top .45s ease;display:none}.ring{outline:4px solid #ff9c5b!important;outline-offset:4px!important;border-radius:5px}
 .brief{position:fixed;inset:0;z-index:2147482999;background:#07101cc2;display:grid;place-items:center;padding:18px}.brief .panel{position:relative;left:auto;top:auto;width:min(500px,96vw);max-height:80vh}.deadline{color:#ffca9e!important}
 @media(max-width:600px){.panel{left:8px;top:74px;max-height:calc(100vh - 85px);width:min(340px,calc(100vw - 16px))}.panel.folded{left:8px}}
 `;
 root.append(style);
 const panel=document.createElement("div");root.append(panel);
 const cursor=document.createElement("div");cursor.className="cursor";root.append(cursor);
 let state:State|null=null,lastRender="",hintText="",narrationText="",demoRunning=false,demoPaused=false,demoAdvance=false,demoFast=false,demoError="",stepSince=Date.now(),seenStep="";
 const escape=(s:string)=>s.replace(/[&<>"']/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]!));
 const post=async(path:string,body:any={})=>{const r=await fetch("/lab/api/"+path,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});const data=await r.json();if(!r.ok)throw new Error(data.error||r.statusText);return data};
 const read=async():Promise<State>=>await (await fetch("/lab/api/state",{cache:"no-store"})).json();
 const step=()=>state?.steps.find(s=>s.ID===state?.next);
 function render(force=false){
  if(!state?.active){panel.innerHTML="";return}
  const r=state.run;const signature=JSON.stringify({r,stateNext:state.next,hintText,demoRunning,demoPaused,force});
  if(!force&&signature===lastRender)return;lastRender=signature;
  const briefingKey="vmguide-brief-"+r.Key+"-"+r.Lesson+"-"+r.Started;
  const briefing=!sessionStorage.getItem(briefingKey)&&!r.Complete;
  const complete=r.Complete;
  const expired=complete&&Date.now()/1000>=r.Deadline;
  const current=step();
  const done=state.steps.filter(s=>r.Evidence[s.ID]).length;
  const deadline=r.Deadline?new Date(r.Deadline*1000).toLocaleTimeString([],{hour:"2-digit",minute:"2-digit"}):"";
  let inner=`<div class="panel ${complete&&r.Exploring&&!expired?"folded":""}"><div class="head"><div><strong>VM Guide · ${escape(state.title)}</strong><small>${r.Mode==="guided"?"Guided":"Demonstration"} · ${escape(r.Key)}</small></div>${!complete?"<button data-action=\"stop\" class=\"quiet\" aria-label=\"Stop investigation\">Stop</button>":""}</div><div class="body">`;
  if(expired){inner+=`<h2>Time is up</h2><p>This run has closed and its data is gone.</p><p>${escape(r.Feedback)}</p><div class="actions"><button data-action="return" class="primary">Return to lessons</button></div>`}
  else if(complete&&r.Exploring){inner+=`<p class="small">Explore until ${deadline}</p><button data-action="review">Review feedback</button>`}
  else if(complete){inner+=`<div class="eyebrow">Finished</div><h2>Evidence recap</h2><p>${escape(r.Feedback)}</p><p class="small">Help used: ${Object.values(r.Help||{}).reduce((a,b)=>a+b,0)} hints. It stays open until ${deadline}.</p><div class="actions"><button data-action="explore" class="primary">Keep exploring</button><button data-action="return">Return to lessons</button></div>`}
  else if(briefing){inner+=`<div class="eyebrow">Brief</div><h2>${escape(state.title)}</h2><p>${escape(state.brief)}</p><div class="actions"><button data-action="begin" class="primary">Begin</button></div><p class="small">This brief closes in 30 seconds.</p>`}
  else {
   inner+=`<div class="eyebrow">Step ${Math.min(done+1,state.steps.length)} of ${state.steps.length}</div><h2>${escape(current?.Title||"Review the evidence")}</h2><div class="progress" aria-label="${done} of ${state.steps.length} steps complete">${state.steps.map(s=>`<span class="${r.Evidence[s.ID]?"done":""}"></span>`).join("")}</div>`;
   if(r.Mode==="demonstration"){
    inner+=`<p>The coach will use the real vmui controls. Watch the query and its result before continuing.</p><div class="narration" id="vmguide-narration">${demoError?escape(demoError):narrationText?escape(narrationText):demoRunning?"Watch this action in vmui.":"Select Play to begin."}</div><div class="actions"><button data-action="play" class="primary">${demoRunning?(demoPaused?"Resume":"Pause"):"Play demonstration"}</button><button data-action="advance">Advance</button><button data-action="speed">${demoFast?"Normal pace":"3× pace"}</button></div>`;
   } else {
    inner+=`<p>Use vmui to produce the evidence. Progress appears after a real query or cardinality result.</p><div class="actions"><button data-action="hint">Hint ${Math.min((r.Help[current?.ID||""]||0)+1,5)}/5</button></div>`;
    if(hintText)inner+=`<div class="hint" role="status">${escape(hintText)}</div>`;
    if(state.next==="answer")inner+=answerForm(r.Lesson);
    if(Date.now()-stepSince>45000)inner+=`<div class="checkin"><strong>Need a hand?</strong><div class="actions"><button data-action="keep">Keep going</button><button data-action="hint">Give me a hint</button><button data-action="show">Show me</button></div></div>`;
   }
  }
  inner+="</div></div>";
  panel.innerHTML=inner;
  const head=panel.querySelector(".head") as HTMLElement|null;
  if(head&&!briefing&&!complete)drag(head);
  panel.querySelectorAll<HTMLButtonElement>("button[data-action]").forEach(b=>b.addEventListener("click",()=>void action(b.dataset.action!)));
  const form=panel.querySelector("form");if(form)form.addEventListener("submit",e=>{e.preventDefault();void submitAnswer(form as HTMLFormElement)});
  if(briefing){setTimeout(()=>{if(!sessionStorage.getItem(briefingKey)){sessionStorage.setItem(briefingKey,"1");render(true)}},30000)}
 }
 function answerForm(lesson:string){
  if(lesson==="orientation")return `<form class="answer"><label for="a1">Label that names the service</label><input id="a1" name="first" required autocomplete="off"><label for="a2">Label that names a replica</label><input id="a2" name="second" required autocomplete="off"><label for="a3">What does the counter value measure?</label><input id="a3" name="third" required autocomplete="off"><button class="primary">Check evidence</button><div class="error" role="alert"></div></form>`;
  if(lesson==="service")return `<form class="answer"><label for="a1">Service that changed</label><select id="a1" name="first"><option value="">Choose service</option>${["gateway","orders","payments","catalog","auth"].map(x=>`<option>${x}</option>`).join("")}</select><label for="a2">Approximate start time (your local clock)</label><input id="a2" name="second" type="datetime-local" required><p class="small">The ratio query you executed is attached as evidence.</p><button class="primary">Check evidence</button><div class="error" role="alert"></div></form>`;
  return `<form class="answer"><label for="a1">Metric family</label><input id="a1" name="first" required autocomplete="off"><label for="a2">ID-like label</label><input id="a2" name="second" required autocomplete="off"><label for="a3">What does the ranking count?</label><select id="a3" name="third"><option value="">Choose one</option><option value="series">Distinct label combinations (series)</option><option value="samples">Samples per second</option></select><button class="primary">Check evidence</button><div class="error" role="alert"></div></form>`;
 }
 async function submitAnswer(form:HTMLFormElement){
  const data=new FormData(form);let second=String(data.get("second")||"");
  if(state?.run.Lesson==="service"&&second)second=new Date(second).toISOString();
  try{const out=await post("answer",{first:String(data.get("first")||""),second,third:String(data.get("third")||"")});if(!out.correct){(form.querySelector(".error") as HTMLElement).textContent=out.message;return}state=out.state;render(true)}catch(e){(form.querySelector(".error") as HTMLElement).textContent=String(e)}
 }
 async function action(name:string){
  if(!state)return;
  const r=state.run;
  if(name==="stop"||name==="return"){await post("stop");location.assign("/");return}
  if(name==="begin"){sessionStorage.setItem("vmguide-brief-"+r.Key+"-"+r.Lesson+"-"+r.Started,"1");render(true);return}
  if(name==="explore"){state=await post("explore");render(true);return}
  if(name==="review"){state=await post("review");render(true);return}
  if(name==="speed"){demoFast=!demoFast;render(true);return}
  if(name==="advance"){demoAdvance=true;demoPaused=false;render(true);return}
  if(name==="play"){if(demoRunning){demoPaused=!demoPaused;render(true)}else{demoError="";narrationText="";demoRunning=true;render(true);void runDemo()}return}
  if(name==="keep"){stepSince=Date.now();render(true);return}
  if(name==="hint"||name==="show"){
   let reply:any;
   do{reply=await post("hint");hintText=reply.hint}while(name==="show"&&reply.rung<5);
   render(true);
   if(reply.rung>=5&&state.next!=="answer"){void demoAction(state.next,true)}
  }
 }
 function drag(handle:HTMLElement){
  handle.onpointerdown=e=>{
   if((e.target as Element).closest("button"))return;
   const box=panel.querySelector(".panel") as HTMLElement;const rect=box.getBoundingClientRect();const dx=e.clientX-rect.left,dy=e.clientY-rect.top;
   handle.setPointerCapture(e.pointerId);
   handle.onpointermove=event=>{box.style.left=Math.max(4,Math.min(innerWidth-box.offsetWidth-4,event.clientX-dx))+"px";box.style.top=Math.max(4,Math.min(innerHeight-box.offsetHeight-4,event.clientY-dy))+"px"};
   handle.onpointerup=()=>{handle.onpointermove=null;handle.onpointerup=null};
  };
 }
 const sleep=(ms:number)=>new Promise(resolve=>setTimeout(resolve,ms));
 async function pausePoint(){while(demoPaused)await sleep(150);await sleep(demoFast?300:1200);while(demoPaused)await sleep(150)}
 async function showTarget(el:HTMLElement){
  el.scrollIntoView({block:"center",behavior:"smooth"});
  const box=el.getBoundingClientRect();cursor.style.display="block";cursor.style.left=(box.left+Math.min(22,box.width/2))+"px";cursor.style.top=(box.top+Math.min(18,box.height/2))+"px";
  const card=panel.querySelector(".panel") as HTMLElement|null;
  if(card){
   const p=card.getBoundingClientRect();
   if(box.left<p.right+8&&box.right>p.left-8&&box.top<p.bottom+8&&box.bottom>p.top-8){
    card.style.left=Math.max(8,innerWidth-card.offsetWidth-14)+"px";
    card.style.top=Math.max(8,innerHeight-card.offsetHeight-14)+"px";
   }
  }
  el.classList.add("vmguide-ring");el.style.outline="3px solid #fb9b57";el.style.outlineOffset="3px";
  await sleep(demoFast?160:500);el.style.outline="";el.style.outlineOffset="";el.classList.remove("vmguide-ring");
 }
 function byText(selector:string,text:string):HTMLElement|null{return [...document.querySelectorAll<HTMLElement>(selector)].find(e=>e.textContent?.trim().toLowerCase()===text.toLowerCase())||null}
 async function waitFor(selector:string,ms=10000):Promise<HTMLElement>{
  const end=Date.now()+ms;while(Date.now()<end){const el=document.querySelector<HTMLElement>(selector);if(el)return el;await sleep(100)}
  throw new Error("vmui control missing: "+selector);
 }
 async function click(el:HTMLElement){await showTarget(el);el.click();await sleep(demoFast?160:400)}
 async function setRange(){
  if(matchMedia("(max-width: 600px)").matches){
   const controls=await waitFor('button[aria-label="controls"]');await click(controls);
   const option=await waitFor('.vm-header-controls-modal .vm-mobile-option-text__label');
   if(option.textContent?.trim()!=="Time range"){
    const label=byText('.vm-header-controls-modal .vm-mobile-option-text__label',"Time range");
    if(!label)throw new Error("Mobile time range control missing");
    await click(label.closest<HTMLElement>(".vm-mobile-option")!);
   }else await click(option.closest<HTMLElement>(".vm-mobile-option")!);
  }else{
   const button=await waitFor('button[aria-label="time range controls"]');await click(button);
  }
  const end=Date.now()+5000;let item:HTMLElement|null=null;
  while(Date.now()<end&&!(item=byText("div","Last 3 hours")))await sleep(100);
  if(!item)throw new Error("Last 3 hours preset missing");
  await click(item);
  if(matchMedia("(max-width: 600px)").matches){
   const close=document.querySelector<HTMLElement>('.vm-header-controls-modal_open button[aria-label="close"]');
   if(close)await click(close);
  }
 }
 async function query(expr:string){
  if(!location.hash.startsWith("#/")||location.hash.startsWith("#/cardinality"))await openQuery();
  const field=await waitFor("textarea.vm-text-field__input_textarea") as HTMLTextAreaElement;
  await showTarget(field);
  const setter=Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value")!.set!;
  setter.call(field,expr);field.dispatchEvent(new Event("input",{bubbles:true}));field.focus();
  await sleep(demoFast?250:600);
  const execute=byText("button","Execute");if(!execute)throw new Error("Execute button missing");
  await click(execute);
 }
 async function openQuery(){
  if(matchMedia("(max-width: 600px)").matches){
   const menu=await waitFor('button[aria-label="menu"]');await click(menu);
  }
  const link=await waitFor('a[href="#/"]');await click(link);await waitFor("textarea.vm-text-field__input_textarea");
 }
 async function openCardinality(){
  if(matchMedia("(max-width: 600px)").matches){
   const menu=await waitFor('button[aria-label="menu"]');await click(menu);
  }
  const explore=byText("nav .vm-header-nav-item_sub","Explore");if(!explore)throw new Error("Explore menu missing");
  await showTarget(explore);
  if(matchMedia("(max-width: 600px)").matches)explore.click();
  else explore.dispatchEvent(new MouseEvent("mouseenter",{bubbles:true}));
  const link=await waitFor('a[href="#/cardinality"]');await click(link);
 }
 function narrate(text:string){narrationText=text;const el=panel.querySelector("#vmguide-narration");if(el)el.textContent=text}
 async function demoAction(id:string,guided=false){
  if(!state)return;
  const lesson=state.run.Lesson;
  try{
   if(id==="query"){narrate("Choose a window first, then run the request counter.");await setRange();await query("shop_http_requests_total")}
   if(id==="scope"){narrate("Open a three-hour window so the earlier baseline is visible.");await setRange();await query("shop_http_requests_total")}
   if(id==="rate"){narrate("A counter accumulates. A rate shows failed requests each second.");await query('sum by (job) (rate(shop_http_requests_total{code="500"}[5m]))')}
   if(id==="compare"){narrate("Divide error rate by all requests for each job. Compare each line with its own earlier level.");await query('sum by (job) (rate(shop_http_requests_total{code="500"}[5m])) / sum by (job) (rate(shop_http_requests_total[5m]))')}
   if(id==="rank"){narrate("The cardinality explorer ranks stored series by metric and label.");await openCardinality()}
   if(id==="check"){narrate("Confirm that the ranked metric is queryable on the Query page.");await openQuery();await query(state.discoveredMetric||"")}
   await waitEvidence(id);
   if(id==="query"&&lesson==="orientation"){
    const table=byText("div","Table");if(table)await click(table);
    await pausePoint();
    const graph=byText("div","Graph");if(graph)await click(graph);
   }
   if(guided){hintText="The coach showed that step in vmui. Inspect the result, then continue.";state=await read();render(true)}
  }catch(error){demoError="Could not complete this vmui action: "+String(error);demoRunning=false;render(true)}
 }
 async function waitEvidence(id:string){
  const end=Date.now()+12000;while(Date.now()<end){state=await read();if(state.run.Evidence[id])return;await sleep(300)}
  throw new Error("vmui did not produce the expected evidence for "+id);
 }
 async function runDemo(){
  if(!state)return;
  const ids=state.steps.filter(s=>s.ID!=="answer").map(s=>s.ID);
  for(const id of ids){
   state=await read();
   if(state.run.Evidence[id])continue;
   await pausePoint();
   await demoAction(id);
   if(!demoRunning)return;
   if(!demoAdvance)await pausePoint();demoAdvance=false;
  }
  try{state=await post("demo-complete");demoRunning=false;cursor.style.display="none";render(true)}catch(error){demoError=String(error);demoRunning=false;render(true)}
 }
 async function sync(){
  try{const fresh=await read();if(!fresh.active){panel.innerHTML="";return}
   if(fresh.next!==seenStep){seenStep=fresh.next;stepSince=Date.now();hintText=""}
   state=fresh;render();
  }catch{}
 }
 document.addEventListener("click",event=>{
  if(!state?.active||state.run.Complete||!(event.target instanceof Element))return;
  if(matchMedia("(max-width: 600px)").matches&&event.target.closest('button[aria-label="controls"],button[aria-label="menu"]')){
   const card=panel.querySelector(".panel") as HTMLElement|null;
   if(card){card.style.left="8px";card.style.top=Math.max(8,innerHeight-card.offsetHeight-8)+"px"}
  }
  const button=event.target.closest("button.vm-execute-group__execute-button");
  if(button){
   const expr=(document.querySelector("textarea.vm-text-field__input_textarea") as HTMLTextAreaElement|null)?.value||"";
   if(expr)void post("action",{kind:"query",expr}).catch(()=>{});
  }
  if(event.target.closest('a[href="#/cardinality"]'))void post("action",{kind:"cardinality"}).catch(()=>{});
 },true);
 void sync();setInterval(()=>void sync(),1200);
})();

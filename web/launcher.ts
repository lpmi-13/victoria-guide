(() => {
 type Lesson={ID:string;Title:string;Goal:string;Duration:string};
 const lessonsEl=document.getElementById("lessons")!;
 const keyInput=document.getElementById("key") as HTMLInputElement;
 const preparing=document.getElementById("preparing")!;
 const prepError=document.getElementById("prep-error")!;
 const note=document.getElementById("active-note")!;
 const words=[["amber","clear","quiet","silver","wild","bright","calm","north"],["river","orbit","cedar","signal","harbor","meadow","summit","forest"],["kite","stone","fox","trail","cloud","lamp","sparrow","bridge"]];
 const newKey=()=>words.map(row=>row[Math.floor(Math.random()*row.length)]).join(" ");
 keyInput.value=localStorage.getItem("vmguide-key")||newKey();
 document.getElementById("new-key")!.addEventListener("click",()=>{keyInput.value=newKey();localStorage.setItem("vmguide-key",keyInput.value)});
 keyInput.addEventListener("change",()=>localStorage.setItem("vmguide-key",keyInput.value));
 const params=new URLSearchParams(location.search);
 function card(l:Lesson,i:number){
  const article=document.createElement("article");article.className="card";
  const num=document.createElement("div");num.className="num";num.textContent="LESSON "+(i+1);
  const h=document.createElement("h2");h.textContent=l.Title;
  const p=document.createElement("p");p.textContent=l.Goal;
  const meta=document.createElement("div");meta.className="meta";meta.textContent=l.Duration+" · Unscored";
  const buttons=document.createElement("div");buttons.className="actions";
  for(const mode of ["demonstration","guided"]){
   const button=document.createElement("button");button.type="button";button.textContent=mode==="guided"?"Try it yourself":"Watch a demonstration";
   if(mode==="demonstration"&&i===0)button.className="primary";
   button.addEventListener("click",()=>start(l.ID,mode));buttons.append(button);
  }
  article.append(num,h,p,meta,buttons);return article;
 }
 async function start(lesson:string,mode:string){
  preparing.hidden=false;prepError.textContent="";
  try{
   const response=await fetch("/lab/api/start",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({lesson,mode,key:keyInput.value.trim()})});
   const data=await response.json();
   if(!response.ok)throw new Error(data.error||"Could not prepare the run");
   location.assign("/vmui/");
  }catch(error){prepError.textContent=String(error);preparing.hidden=false}
 }
 Promise.all([fetch("/lab/api/catalog").then(r=>r.json()) as Promise<Lesson[]>,fetch("/lab/api/state").then(r=>r.json())]).then(([lessons,state])=>{
  lessons.forEach((l,i)=>lessonsEl.append(card(l,i)));
  if(state.active){note.hidden=false;note.textContent="Starting another lesson replaces the current run and its data."}
  if(params.has("lesson")){
   const lesson=params.get("lesson")!;
   const mode=params.get("mode")||"guided";
   const match=lessons.find(l=>l.ID===lesson);
   if(match&&["guided","demonstration"].includes(mode))start(lesson,mode);
  }
 }).catch(()=>{lessonsEl.textContent="The lab is starting. Reload in a moment."});
})();

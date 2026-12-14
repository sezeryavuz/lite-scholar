'use strict'
// SPDX-License-Identifier: Apache-2.0
// A second <img> with the same URL can reuse the browser's decoded image
// without making a new request. Recheck access on each page selection.
function readPage(edition,number){
  return request('editions/'+encodeURIComponent(edition)+'/page?number='+number)
}
// Paint from the same decoded page when changing the view. A late helper
// response must never enable confirmation on a different passage.
function drawPassage(span,m,p,current,onReady){
  const loc=p.locator
  const boxes=loc.boxes||[loc.box]
  const valid=b=>Array.isArray(b)&&b.length===4&&b.every(v=>Number.isFinite(v)&&v>=0&&v<=1)&&b[0]<b[2]&&b[1]<b[3]
  const status=el('p','Loading physical page '+loc.page+'…')
  status.setAttribute('role','status')
  span.append(el('p','Printed '+(loc.printed||'unknown')+' · original SHA-256'),el('code',m.original),status)
  if(!valid(loc.box)||!Array.isArray(boxes)||!boxes.length||!boxes.every(valid)){
    status.textContent='No reliable page region. Check the edition and choose another passage.'
    status.className='warning'
    return
  }
  const view=el('div',undefined,'page-view'),canvas=el('canvas')
  view.tabIndex=0
  view.setAttribute('role','region')
  view.setAttribute('aria-label','Page comparison. Use the arrow keys to pan.')
  canvas.setAttribute('role','img')
  canvas.setAttribute('aria-label','Physical page '+loc.page+', printed '+(loc.printed||'unknown')+'. Selected text: '+p.quote)
  view.append(canvas)
  let image,marked=true
  function center(){
    const [x,y,r,b]=boxes[0]
    // Apply both coordinates together, even during an earlier keyboard pan.
    view.scrollTo({
      left:(x+r)*canvas.clientWidth/2-view.clientWidth/2,
      top:(y+b)*canvas.clientHeight/2-view.clientHeight/2,
      behavior:'instant'
    })
  }
  // A native key scroll may finish after the user fits and enlarges the
  // page again. Pan in discrete steps and let the document take over at edges.
  view.addEventListener('keydown',event=>{
    if(event.defaultPrevented||event.altKey||event.metaKey||event.ctrlKey||event.shiftKey)return
    const left=event.key==='ArrowLeft'?-40:event.key==='ArrowRight'?40:0
    const top=event.key==='ArrowUp'?-40:event.key==='ArrowDown'?40:0
    if(!left&&!top)return
    const x=view.scrollLeft,y=view.scrollTop
    view.scrollBy({left,top,behavior:'instant'})
    if(view.scrollLeft!==x||view.scrollTop!==y)event.preventDefault()
  })
  function paint(){
    const c=canvas.getContext('2d')
    c.clearRect(0,0,canvas.width,canvas.height)
    c.drawImage(image,0,0)
    if(marked)for(const [x,y,r,b] of boxes){
      const region=[x*canvas.width-6,y*canvas.height-6,(r-x)*canvas.width+12,(b-y)*canvas.height+12]
      c.lineWidth=3;c.strokeStyle='#b94f00';c.strokeRect(...region)
      c.fillStyle='#ffc11344';c.fillRect(...region)
    }
  }
  const zoom=button('Enlarge region',()=>{
    zoom.textContent=view.classList.toggle('enlarged')?'Fit page width':'Enlarge region'
    center()
  })
  const highlight=button('Hide highlight',()=>{
    marked=!marked
    paint()
    highlight.textContent=marked?'Hide highlight':'Show highlight'
  })
  const controls=row(zoom,highlight)
  controls.classList.add('page-tools')
  const retry=button('Retry page',()=>load(true))
  retry.hidden=controls.hidden=view.hidden=true
  span.append(retry,controls,view)
  async function load(retrying){
    retry.hidden=true
    status.className=''
    status.textContent='Loading physical page '+loc.page+'…'
    const active=()=>current()&&view.isConnected
    try{
      const bitmap=await readPage(m.id,loc.page)
      if(!active()){bitmap.close();return}
      image=bitmap
      canvas.width=image.width;canvas.height=image.height
      paint()
    }catch(error){
      image?.close()
      if(!active())return
      if([403,404,410].includes(error.status))return hideInaccessibleResearch('Page access changed.')
      status.textContent='Page unavailable. Check the helper and current rights.'
      status.className='warning'
      retry.hidden=false
      if(retrying&&document.activeElement===document.body)retry.focus({preventScroll:true})
      return
    }
    status.textContent=''
    controls.hidden=view.hidden=false
    center()
    onReady()
    if(retrying&&document.activeElement===document.body)zoom.focus({preventScroll:true})
  }
  load(false)
}

function compareOtherPage(span,m,loc){
  const page=field('Jump to physical page')
  page.input.type='number';page.input.min=1;page.input.max=200;page.input.value=loc.page
  const adjacent=el('div')
  span.append(detail('Inspect another page',page.label,button('Open page',async()=>{
    const n=Number(page.value)
    if(!Number.isInteger(n)||n<1||n>200)throw Error('Choose a physical page from 1 to 200.')
    const loading=el('p','Loading physical page '+n+'…')
    adjacent.replaceChildren(loading)
    let bitmap
    try{
      bitmap=await readPage(m.id,n)
      if(!loading.isConnected)return
      const image=el('canvas')
      image.setAttribute('role','img')
      image.setAttribute('aria-label','Physical page '+n+'. Visual comparison only.')
      image.width=bitmap.width;image.height=bitmap.height
      image.getContext('2d').drawImage(bitmap,0,0)
      adjacent.replaceChildren(image)
    }catch(error){
      if(!loading.isConnected)return
      if([403,404,410].includes(error.status))return hideInaccessibleResearch('Page access changed.')
      adjacent.replaceChildren(el('p','No page available. Check the number or permissions.'))
    }finally{bitmap?.close()}
  }),adjacent))
}

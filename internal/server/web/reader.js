// SPDX-License-Identifier: Apache-2.0
'use strict'

// The reading desk is read-only. A quotation must still go through the
// edition-specific review and visual comparison in the results workspace.
function readingLabel(m){
  if(m.sha256)return m.media==='application/pdf'?'Open PDF':'Read document'
  return m.abstract?'Read abstract':'View record'
}

function recordSheet(item){
  const m=item.edition,b=item.bibliography||{}
  const sheet=el('section',undefined,'sheet')
  sheet.dir='auto'
  sheet.append(el('small',[providerName(m.source),m.kind?.replaceAll('-',' '),m.date].filter(Boolean).join('   ·   ')),el('h2',m.title))
  if(item.authors?.length)sheet.append(el('p',item.authors.join(', '),'byline'))
  const citation=[b['container-title'],b.publisher,b.volume&&'Vol. '+b.volume,b.issue&&'Issue '+b.issue,b.page&&'pp. '+b.page].filter(Boolean)
  if(citation.length)sheet.append(el('p',citation.join(' · ')))
  if(m.abstract)sheet.append(el('h3','Abstract'),el('div',m.abstract,'prose'))
  if(item.subjects?.length)sheet.append(el('h3','Subjects'),el('p',item.subjects.join(' · ')))
  const facts=el('dl')
  for(const [label,value] of [['DOI',m.doi],['Source',m.link],['Version',m.version!=='unspecified'&&m.version],['License',b.license]]){
    if(value)facts.append(el('dt',label),el('dd',value))
  }
  if(facts.childElementCount)sheet.append(facts)
  if(item.identifier_warning)sheet.append(el('p',item.identifier_warning,'warning'))
  if(m.conflicts?.length)sheet.append(el('p','Check conflicting fields · '+m.conflicts.join(', '),'warning'))
  sheet.append(el('p',m.sha256?'Use the document view to check the source.':
    'Only the publication record is saved. '+(profile.metadata_only?'PDF files require a full installation.':'If you have a permitted PDF, import it in Library.'),'availability'))
  return sheet
}

// Translate the selected DOM range back to original UTF-8 coordinates.
// Never infer a match by searching for words that might occur twice.
function selectionButton(prose,offset,review){
  let pointerRange
  const selected=()=>{
    const selection=window.getSelection()
    return selection?.rangeCount&&!selection.isCollapsed?selection.getRangeAt(0).cloneRange():null
  }
  const check=button('Check selection',async event=>{
    const range=event.detail&&pointerRange||selected()
    pointerRange=null
    if(!range||range.collapsed)throw Error('Select words on this page first.')
    if(!prose.contains(range.commonAncestorContainer))throw Error('Select only the document text.')
    const prefix=range.cloneRange()
    prefix.selectNodeContents(prose)
    prefix.setEnd(range.startContainer,range.startOffset)
    const encoder=new TextEncoder()
    const length=encoder.encode(range.toString()).length
    if(!length||length>2048)throw Error('Choose a shorter passage.')
    const start=offset+encoder.encode(prefix.toString()).length
    await dismissPanel()
    await review(start,start+length)
  })
  // Clicking a toolbar button can collapse the selection before click fires.
  check.onpointerdown=()=>{pointerRange=selected()}
  check.onpointercancel=()=>{pointerRange=null}
  return check
}

async function openDocument(id,first=1,review){
  const path='editions/'+encodeURIComponent(id)
  const root=el('div',undefined,'reading')
  const stage=el('div',undefined,'viewport')
  const status=el('div','Opening document…','read-status')
  status.setAttribute('role','status')
  stage.tabIndex=0
  stage.setAttribute('role','region')
  stage.setAttribute('aria-label','Document')
  root.append(status,stage)
  panel('Reader',root)
  $('modal').scrollTop=0
  const active=()=>root.isConnected&&$('modal').open
  function failed(error,retry){
    if(!active())return
    if([403,404,410].includes(error.status))return hideInaccessibleResearch('Document access changed.')
    stage.replaceChildren()
    status.replaceChildren(el('span','Unable to open this view. Check the saved file and reading permissions. ','warning'),button('Retry',retry))
  }
  let item
  try{item=await request(path)}catch(e){return failed(e,()=>openDocument(id,first,review))}
  if(!active())return
  const m=item.edition
  if(m.id!==id)return hideInaccessibleResearch('Edition changed.')
  const pdf=!!m.sha256&&m.media==='application/pdf'
  $('panelTitle').textContent=m.title
  const tools=row()
  tools.classList.add('read-tools')
  root.prepend(tools)
  const views=row()
  views.setAttribute('role','group')
  views.setAttribute('aria-label','Reading view')
  tools.append(views)
  const notice=[item.warning!=='unchecked'&&item.warning,m.rights?.attribution,m.rights?.limits].filter(Boolean)
  if(notice.length)root.insertBefore(el('p',notice.join(' · '),'warning'),stage)
  const position=field(pdf?'Physical page':'Text section')
  const input=position.input
  input.type='number';input.min='1';input.value=first;input.required=true
  const total=el('span')
  const prev=button('‹',()=>go(number-1)),next=button('›',()=>go(number+1))
  prev.setAttribute('aria-label',pdf?'Previous page':'Previous section')
  next.setAttribute('aria-label',pdf?'Next page':'Next section')
  const move=el('form',undefined,'row pager')
  move.append(prev,position.label,total,next)
  move.onsubmit=act(()=>{if(Number(input.value)!==number)go(Number(input.value))})
  input.onchange=()=>{if(input.validity.valid&&Number(input.value)!==number)go(Number(input.value))}
  const size=field('View size',['Fit width','Fit page','75%','125%','150%','200%'])
  size.input.selectedIndex=matchMedia('(min-width: 960px)').matches?2:0
  const font=field('Type size',['Small text','Normal text','Large text','Extra large'])
  font.input.selectedIndex=1
  const selectionTools=el('div')
  tools.append(move,selectionTools,size.input,font.input)
  let view=pdf?'PDF':m.sha256?'Text':'Record',number=first,count=0,sequence=0
  function resize(){
    stage.className='viewport scale-'+size.input.selectedIndex+' type-'+font.input.selectedIndex
  }
  size.input.onchange=font.input.onchange=resize
  resize()
  function controls(){
    for(const b of views.children)b.setAttribute('aria-pressed',String(b.textContent===view))
    size.input.hidden=view!=='PDF'
    font.input.hidden=view==='PDF'
    move.hidden=view==='Record'||!pdf&&count<=1
    prev.disabled=number<=1
    next.disabled=!count||number>=count
    input.value=number
    if(count)input.max=count
    total.textContent=count?'of '+count:''
  }
  for(const name of [pdf&&'PDF',m.sha256&&'Text','Record'].filter(Boolean)){
    views.append(button(name,()=>{if(view!==name){view=name;go(number)}}))
  }
  if(!m.sha256)views.replaceChildren(el('span','Bibliographic record'))
  async function go(n){
    if(!active()||!Number.isInteger(n)||n<1||count&&n>count)return
    const ticket=++sequence,current=()=>active()&&ticket===sequence
    number=n
    controls()
    $('error').textContent=''
    selectionTools.replaceChildren()
    status.classList.remove('sr')
    stage.replaceChildren()
    stage.scrollTo(0,0)
    if(view==='Record'){
      stage.append(recordSheet(item))
      status.textContent=''
      return
    }
    status.textContent='Loading '+(pdf?'page ':'section ')+n+'…'
    let image
    try{
      const page=await request(path+'/reading?number='+n)
      if(!current())return
      if(page.edition!==id||page.sha256!==m.sha256||page.physical!==pdf||page.number!==n||
         !Number.isInteger(page.count)||n>page.count||count&&page.count!==count){
        return hideInaccessibleResearch('Document identity changed.')
      }
      count=page.count
      controls()
      if(view==='PDF'){
        image=await readPage(id,n)
        if(!current())return
        const canvas=el('canvas')
        canvas.width=image.width;canvas.height=image.height
        canvas.setAttribute('role','img')
        canvas.setAttribute('aria-label','Physical page '+n+' of '+count+'. Choose Text for the extracted words.')
        canvas.getContext('2d').drawImage(image,0,0)
        stage.append(canvas)
        status.textContent='Showing physical page '+n+' of '+count
        status.classList.add('sr')
      }else{
        const sheet=el('section',undefined,'sheet')
        const captions=el('small',pdf?'Extracted text   ·   Physical page '+n:'Document text'+(count>1?'   ·   Section '+n:''))
        const prose=el('div',page.text||'No text layer on this page.','prose')
        prose.dir='auto'
        if(review&&page.text)selectionTools.append(selectionButton(prose,page.start,review))
        sheet.append(captions,prose)
        if(page.truncated)sheet.append(el('p','Text shortened. Switch to PDF to read the complete page.','warning'))
        stage.append(sheet)
        status.textContent=pdf?'Text order may differ. Check the PDF before quoting.':'Showing text section '+n+' of '+count
        status.classList.toggle('sr',!pdf)
      }
    }catch(e){
      if(!current())return
      failed(e,()=>go(n))
      if(view==='PDF'&&active())status.append(button('Read text instead',()=>{view='Text';go(n)}))
    }finally{image?.close()}
  }
  stage.onkeydown=event=>{
    if(event.altKey||event.metaKey||event.ctrlKey||event.shiftKey||move.hidden||stage.scrollWidth>stage.clientWidth)return
    if(event.key!=='ArrowRight'&&event.key!=='ArrowLeft')return
    event.preventDefault()
    go(number+(event.key==='ArrowRight'?1:-1))
  }
  stage.focus({preventScroll:true})
  await go(first)
}

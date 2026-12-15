'use strict'
const production=document.body.classList.contains('engine')
const $ = id => document.getElementById(id)
const quantity=(value,word)=>value+' '+word+(value===1?'':'s')
const el = (tag, text, cls) => {
  const e = document.createElement(tag)
  if (text !== undefined) e.textContent = text
  if (cls) e.className = cls
  return e
}
const showError = error => { $( $('modal').open ? 'error' : 'message').textContent = error.message || 'Operation interrupted. Reopen the saved snapshot.' }
const act = fn => async e => {
  e?.preventDefault()
  $('message').textContent = $('error').textContent = ''
  try { await fn(e) } catch (error) { showError(error) }
}
function button(label, fn, primary) {
  const b = el('button', label, primary ? 'primary' : '')
  b.type = 'button'
  b.onclick = act(fn)
  return b
}
const row = (...nodes) => { const e = el('div', undefined, 'row'); e.append(...nodes); return e }
const detail = (title, ...nodes) => { const e = el('details'); e.append(el('summary',title), ...nodes); return e }
const field = (name, type='input') => {
  const label = el('label',name)
  const input = Array.isArray(type) ? el('select') : el(type)
  input.setAttribute("aria-label",name)
  if (Array.isArray(type)) for (const x of type) input.add(new Option(x,x))
  label.append(input)
  return {label, input, get value(){return input.value}}
}
let csrf='', announcements=false, briefs=false, run, question, hits=[], events=[], selected, language='en'
let navigation=0, inspection=0
function resetReading(){
  ++navigation
  ++inspection
  closeQueue()
  hits=[];events=[];selected=run=undefined
  for(const id of ['list','reader','lanes','coverage'])$(id).replaceChildren()
  for(const b of $('tools').querySelectorAll('button'))b.disabled=true
  return navigation
}
async function request(path,body,method,signal,expected) {
  const headers={'X-CSRF':csrf}
  const reviewWrite=body!==undefined&&['decisions','evidence','claims','relations','notices'].includes(path)
  if(reviewWrite){
    if(!Number.isSafeInteger(events.revision))throw Error('Missing review revision. Reopen the snapshot.')
    headers['If-Match']='"'+events.revision+'"'
  }
  if(expected)headers['If-Match']='"'+expected+'"'
  if (body!==undefined) {
    headers['Idempotency-Key']=crypto.randomUUID()
    if (!(body instanceof FormData)) {headers['Content-Type']='application/json';body=JSON.stringify(body)}
  }
  const r=await fetch('/v1/'+path,{headers,body,signal,method:method || (body===undefined?'GET':'POST'),cache:'no-store',redirect:'error'})
  if(!r.ok) {
    const v=await r.json()
    const retry=r.headers.get('Retry-After')
    if(r.status===401&&csrf){
      resetVisibleResearch()
      $('workspace').hidden=true
      location.reload()
      throw Error('The session expired. Please sign in again.')
    }
    if(r.status===429&&v.error?.code==='rate'&&retry)throw Error('Local session limit reached. Retry in '+retry+' seconds.')
    if(path==='example'&&r.status===409)throw Error(language==='tr'?'Örnek çalışma için yeni bir veri dizini kullanın. İçe aktardığınız belgeleri burada arayabilirsiniz.':'The example needs a fresh data directory. Search your imported sources here or start a separate library for the example.')
    if(path.endsWith('/locate')&&r.status===409)throw Error('Several matches. Clear the literal and enter the original byte range.')
    if(path.endsWith('/locate')&&r.status===404)throw Error('No unique match. Check the exact spelling, line breaks and edition.')
    if(v.error?.code==='unverifiable_region')throw Error('The text layer and visible page could not be matched. No quotation was verified. Inspect the printed page and choose another passage.')
    if(path==='evidence'&&v.error?.code==='edition_mismatch')throw Error('These words, coordinates or table labels do not match this edition. Check the row, header, sign, unit and printed note on the page.')
    if(reviewWrite&&r.status===412){
      const target=$('modal').open?$('panel'):$('reader')
      if(!target.querySelector('.reopen-review')){
        const refresh=button('Discard draft and reload review',async()=>{
          $('modal').close()
          await openRun(run.id)
        })
        refresh.className='reopen-review'
        target.append(refresh)
      }
      throw Error('Another review was saved. Copy any unsaved work before reloading. Check current rights, notices and decisions.')
    }
    if(production&&v.error?.code){
      const message=errorMessage(v.error.code)
      if(message){const issue=Error(message);issue.status=r.status;throw issue}
    }
    const problem=Error((v.error?.code || v.state || 'Request failed')+' ('+r.status+'). Check access, limits and the selected edition.')
    problem.status=r.status
    throw problem
  }
  if(/^editions\/[^/]+\/page\?number=\d+$/.test(path)){
    if(r.headers.get('Content-Type')!=='image/png')throw Error('The page has an unexpected format.')
    return createImageBitmap(await r.blob())
  }
  const value=await r.json()
  if(path.endsWith('/review-state')){
    const revision=r.headers.get('X-Review-Revision')
    if(!Array.isArray(value.events)||!revision||!/^\d+$/.test(revision)||value.revision!==Number(revision)||!Number.isSafeInteger(value.withheld_claims)||(value.issues&&!Array.isArray(value.issues)))throw Error('Invalid review state. Check the server version.')
    Object.defineProperties(value.events,{revision:{value:value.revision},issues:{value:value.issues||[]},withheld:{value:value.withheld_claims}})
    return value.events
  }
  return value
}
function eraseInputs(root) {
  for(const input of root.querySelectorAll('input[type="password"],input[data-sensitive]'))input.value=''
}
window.addEventListener('pagehide',()=>eraseInputs(document))
function panel(name,...nodes) {
  eraseInputs($('panel'))
  $('panelTitle').textContent=name
  $('panel').replaceChildren(...nodes)
  $('error').textContent=''
  if(!$('modal').open) $('modal').showModal()
}
$('close').onclick=()=>$('modal').close()
$('modal').onclose=()=>{
  if($('modal').open)return
  $('panelTitle').textContent=''
  eraseInputs($('panel'))
  $('panel').replaceChildren()
}
async function dismissPanel(){
  const dialog=$('modal')
  if(dialog.open)await new Promise(resolve=>{
    dialog.addEventListener('close',resolve,{once:true})
    dialog.close()
  })
}
async function start(){
  const session=await request('session')
  csrf=session.csrf
  briefs=!!session.briefs
  announcements=!!session.announcements
  $('welcome').hidden=true
  $('workspace').hidden=document.querySelector('nav').hidden=false
  if(production){$('logout').hidden=false;return home()}
  const qs=await request('searches')
  if(qs.length) await openQuestion(qs[0])
  else if(!question){
    const hint=el('p',firstSearchHint())
    hint.id='first-search'
    $('coverage').replaceChildren(hint)
  }
}
function firstSearchHint(){
  return language==='tr'
    ? 'İzinli bir kaynağı içe aktarın ve yerel arama yapın. Örnek çalışma yalnızca yeni bir kütüphaneye kurgusal veriler ekler. Simülasyon hazır örnekler kullanır.'
    : 'Import a permitted source and search locally. Open synthetic study adds fictional records to a fresh library. Simulate discovery uses fixed examples.'
}
$('login').onsubmit=act(async()=>{
  const code=$('code').value.trim()
  $('code').value=''
  const r=await fetch('/v1/session',{method:'POST',body:code,redirect:'error'})
  if(!r.ok){await signInHelp();throw Error('Sign-in failed. Check the code or sign the current challenge again.')}
  await start()
})
if(!production)$('public-search').onclick=act(connections)
$('logout').onclick=act(async()=>{await request('session',{},'DELETE');accessUpdates?.postMessage('logout');location.reload()})
if(!production)$('sample').onclick=act(async()=>{const x=await request('example',{});await openQuestion(await request('searches/'+x.question),x.run)})
if(!production)$('new').onclick=()=>{
  resetReading()
  $('message').textContent=''
  strategy.open();$('heading').textContent='What are you investigating?'
  $('mode').textContent='New local question'
  $('tools').hidden=true
  question=undefined
  $('query').focus()
}
if(!production)$('library').onclick=act(async()=>{
  const qs=await request('searches')
  panel('Saved questions',el('h2',qs.length?'Select a question':language==='tr'?'Henüz kayıtlı soru yok':'No saved questions yet'))
  if(!qs.length)$('panel').append(el('p',language==='tr'?'İçe aktarılan kayıtları bulmak için yerel arama yapın. İlk aramanız burada görünecek.':'Search locally to find imported records. Your first search will appear here.'))
  for(const q of qs) $('panel').append(el('p','Revision '+q.revision+' · '+q.created),button(q.original,async()=>{$('modal').close();await openQuestion(q)}))
})
const strategy=production?null:createStrategyEditor()
async function openQuestion(q,id,target){
  const ticket=resetReading()
  $('tools').hidden=true
  $('message').textContent='Opening question…'
  question=q
  if(production)enterStudy()
  else strategy.open(q)
  $('heading').textContent=language==='tr'&&q.turkish?q.turkish:q.original
  const runs=await request('searches/'+q.id+'/runs')
  if(ticket!==navigation)return
  $('message').textContent=''
  $('runs').replaceChildren()
  runs.forEach((r,i)=>$('runs').add(new Option(r.length<10?r:'Run '+(runs.length-i)+' · '+r.slice(-6),r)))
  if(runs.length) await openRun(id||runs[0],target)
  else{
    $('mode').textContent='Saved question / revision '+q.revision
    if(production){$('message').textContent='No saved results yet. Return to search to start a new run.';return}
    $('protocol').open=true
    $('message').textContent='No runs yet. View the saved expression to search this revision.'
  }
}
$('runs').onchange=act(()=>openRun($('runs').value))
$('refresh').onclick=act(async()=>{
  const x=await request('searches/'+question.id+'/runs',{base:run.id,mode:'local'})
  await openQuestion(question,x.run)
  await changes()
})
function setReviewState(view) {
  events=view
  $('citation-alert')?.remove()
  $('export').disabled=!!view.issues.length
  if(!view.issues.length)return
  const alert=el('div',undefined,'row')
  alert.id='citation-alert'
  const count=quantity(view.issues.length,'citation check')+' pending · '+quantity(view.withheld,'claim')+' withheld'
  const notice=el('p',count,'warning')
  notice.setAttribute('role','status')
  alert.append(notice,button('Review citations',showCitationIssues))
  $('coverage').prepend(alert)
}
function showCitationIssues(){
  const reasons={
    integrity:'The saved event or the original bytes failed an integrity check.',
    mismatch:'The recorded words, edition or coordinates did not match.',
    unmapped:'The visible page could not be matched to the text layer.',
    reader_unavailable:'The isolated PDF reader is unavailable.',
    check_failed:'The citation could not be checked.'
  }
  const rows=events.issues.map(issue=>{
    const card=el('section',undefined,'finding')
    const hit=hits.find(h=>h.edition===issue.edition)
    card.append(el('h3',hit?.title||'Edition unavailable'),
      el('p',reasons[issue.reason]||reasons.check_failed),
      el('p','Edition '+issue.edition+' · event '+issue.event))
    if(hit)card.append(inspectLink(issue.edition,'Inspect edition'))
    return card
  })
  panel('Citation checks',el('h2','Review before citing'),
    el('p','Quotations for these editions and '+quantity(events.withheld,'linked claim')+' are hidden. Export is paused. Other sources remain available.'),
    el('p','Check the isolated reader or recover the matching original from a verified backup. A different copy needs a separate edition and a new visual review.'),
    button('Check citations again',async()=>{
      $('modal').close()
      await openRun(run.id)
      if(run&&!events.issues.length)$('message').textContent='All stored citation checks passed for the accessible editions.'
    },true),...rows)
}
async function openRun(id,target){
  const ticket=resetReading()
  $('message').textContent='Reading snapshot…'
  $('runs').value=id
  $('tools').hidden=false
  let snapshot,items,reviews
  try{
    snapshot=await request('runs/'+id+'?limit=100')
    if(ticket!==navigation)return
    items=snapshot.hits||[]
    let cursor=snapshot.next_cursor
    while(cursor){
      const page=await request('runs/'+id+'/hits?limit=100&cursor='+encodeURIComponent(cursor))
      if(ticket!==navigation)return
      snapshot.training||=page.training
      items.push(...page.hits)
      cursor=page.next_cursor
    }
    reviews=await request('runs/'+id+'/review-state')
  }catch(e){
    if(ticket!==navigation)return
    $('mode').textContent='Snapshot unavailable'
    $('list').replaceChildren(button('Retry snapshot',()=>openRun(id)))
    throw e
  }
  if(ticket!==navigation)return
  run=snapshot;hits=items
  for(const b of $('tools').querySelectorAll('button'))b.disabled=false
  $('mode').textContent=(run.mode==='connected'?localize('Provider search','Sağlayıcı araması'):run.mode==='practice'?localize('Offline exercise','Çevrimdışı örnek'):run.mode==='attachment'?'Local file comparison':run.mode==='copy'?'Simulated copy inspection':run.mode==='example'?'Synthetic study':['simulation','context','graph'].includes(run.mode)?'Simulated discovery':'Local search')+'  /  '+run.created.slice(0,10)+'  /  revision '+run.revision
  $('message').textContent=''
  $('changes').disabled=!run.base && $('runs').options.length<2
  if(production){
    if(run.training||!['local','connected','attachment','collection'].includes(run.mode)||hits.some(x=>x.source==='fixture'||x.source?.startsWith('practice_'))){
      $('tools').hidden=true
      $('message').textContent='This historical exercise is separate from research. Use the offline practice interface to inspect it.'
      return
    }
    showCoverage()
  }
  const gaps=run.sources.filter(x=>!['ok','empty'].includes(x.status))
  const coverage=gaps.length?localize('Partial coverage · ','Kısmi kapsama · ')+gaps.map(x=>x.source+' '+(x.reason||x.status)).join(', '):'Searched selected sources only'
  if(!production){
  const count=new Set(hits.map(h=>h.study).filter(Boolean)).size
  const threads=new Set(hits.filter(h=>h.lane==='discussion'&&h.source!=='local'&&!h.selected_file).map(h=>h.family)).size
  $('coverage').replaceChildren(detail(coverage+' · '+quantity(count,'linked trial')+' · '+quantity(threads,'thread'),
    ...run.sources.map(c=>el('p',[c.source,c.status,c.source==='oai_demo'||run.mode==='connected'?c.operation:'',quantity(c.observed||0,'observation'),c.omitted?c.omitted+' omitted locally':'',removedListings(c),c.reason,c.checkpoint,c.preserved?'retained · '+(c.finished||'check time unavailable'):'',quantity(c.attempts||0,'attempt'),c.cache&&c.cache!=='not cached'?'cache '+c.cache:'',c.shared_receipt?'shared request · counted once by the installation':'',c.page?'page '+c.page:'',c.total!=null?'source total '+c.total:'',c.frontier?.length?c.frontier.length+(c.operation==='context'?' unvisited or unverified':' pending'):'',c.translation_loss,c.provider_translation?'Provider translation · '+c.provider_translation:'',c.selected_ids?.length?'Selected IDs · '+c.selected_ids.join(', '):'',c.request].filter(Boolean).join(' · '))),
    el('p','Gaps and undated records require review. Threads, news and datasets add no independent trial confirmations.')))
  if(['simulation','context'].includes(run.mode)&&run.sources.some(x=>x.source==='hn_search'||x.source==='hn_official')) {
    const actions=row()
    if(run.sources.some(c=>c.source==='hn_search'&&!['ok','empty'].includes(c.status)))
      actions.append(el('p','Topic search incomplete. A recent official sample checks only story titles and URLs. Historic comments and older stories can be missed.','warning'))
    if(run.context?.pending?.length)actions.append(button('Resume missing context',()=>threadPreview(run.context.mode,run.context.root||'',true)))
    else actions.append(button('Preview recent HN sample',()=>threadPreview('recent')))
    if(run.context){
      const t=run.context
      const count=t.starts??'unrecorded'
      actions.append(el('p',Object.keys(t.visited||{}).length+' visited · '+(t.pending?.length||0)+' pending · '+count+' starts · '+(t.from||'unknown')+' to '+(t.to||'unknown')))
      const info=detail('Context requests and gaps',
        el('p',(t.filtered||0)+' filtered locally · '+(t.omitted||0)+' outside the sample or ID list limit'),
        el('p','Resumable IDs · '+(t.pending?.map(n=>n.id).join(', ')||'none')),
        el('p','Outside limits or unconfirmed · '+(t.excluded?.join(', ')||'none')),
        el('p','Removed or absent · '+(t.removed?.join(', ')||'none')))
      for(const [i,route] of (t.routes||[]).entries())info.append(el('p',(i+1)+' · '+route))
      actions.append(info)
    }
    $('coverage').append(actions)
  }
  const seeds=hits.filter(h=>['openalex','crossref'].includes(h.source)&&h.lane==='research')
  archiveReceipts(run,$('coverage'))
  attachmentCoverage(run,$('coverage'))
  if(run.mode==='simulation'&&!run.schedule)windowActions(run,question,$('coverage'))
  if(run.mode==='simulation'&&seeds.length)$('coverage').append(button('Trace citations',()=>pickGraph(seeds)))
  if(run.discovery_plan&&run.mode==='connected'){
    const current=run
    titleScreen(current,$('coverage'))
    const actions=row(button(localize('Preview public refresh','Dış yenilemeyi önizle'),()=>previewPublic({...current.discovery_plan,base:current.id,resume:false})))
    if(!run.coverage_complete&&!run.discovery_plan.file_sha256)actions.append(button(localize('Preview missing routes','Eksik istekleri önizle'),()=>previewPublic({...current.discovery_plan,base:current.id,resume:true})))
    $('coverage').append(actions)
  }
  if(run.graph)$('coverage').append(drawGraph(run.graph))
  if(run.windows?.length) {
    const details=run.windows.map(p=>el('p',[p.source,p.basis,p.from,p.through,p.gap?'Gap · '+p.gap:p.checked?'Checked '+p.checked:'No recorded check time',p.high?'High water '+p.high+' · '+p.ties.length+' tied identifiers':'',p.cursor_expires?'Cursor expires '+p.cursor_expires:''].filter(Boolean).join(' · ')))
    $('coverage').firstChild.append(detail('Checkpoints and missed intervals',...details))
  }
  if(run.recipe?.includes('candidates1')&&run.observations?.length)
    $('coverage').append(button('Original result lists',showOriginalLists))
  if(run.schedule)$('coverage').append(el('p','Synthetic occurrence · '+run.schedule.simulated_at+' · metadata only'))
  }
  setReviewState(reviews)
  $('reader').replaceChildren()
  filterLane('all')
  if(target){
    const h=hits.find(item=>item.edition===target.edition&&item.sha256===target.hash)
    if(!h)throw Error('Access or contents changed. Recheck this edition.')
    await inspect(h,true,undefined,target)
    if(navigation===ticket)$('reader').focus()
  }else if(hits.length){
    const verified=run.mode==='copy'&&run.sources.find(c=>!c.preserved&&c.status==='ok'&&['jats','pdf'].includes(c.operation))
    const chosen=run.mode==='attachment'?hits.find(h=>h.edition===run.attachment):verified&&hits.find(h=>h.source===verified.source&&h.sha256)
    await inspect(chosen||hits[0],false)
  }
}
function filterLane(lane) {
  closeQueue()
  $('lanes').replaceChildren()
  $('list').replaceChildren()
  if(production)resultOrder()
  const matches=(h,k)=>k==='all'||h.lane===k||(k==='date review'&&h.date_review)
  for(const k of ['all','research','data','discussion','news','relationships','date review']) {
    const n=hits.filter(h=>matches(h,k)).length
    if(!n)continue
    const b=button(k[0].toUpperCase()+k.slice(1)+' '+n,()=>filterLane(k))
    b.dataset.lane=k
    b.setAttribute('aria-pressed',String(k===lane))
    $('lanes').append(b)
  }
  if(!hits.length){
    const location=run.coverage_complete&&run.mode==='simulation'&&run.sources.every(c=>c.operation==='locate')
    const checked=run.coverage_complete&&run.mode==='simulation'&&run.sources.every(c=>c.source==='pmc_id')
    const message=checked?'Identifier check only':location?'Location check only':!run.coverage_complete?'No accessible results · incomplete coverage':run.mode==='connected'?'No matches in the selected sources':run.mode==='simulation'?'No titles in the selected sample':'No local matches'
    $('list').append(el('h2',message),el('p',checked?'See the archive check for version and manuscript status. This lookup adds no papers.':location?'Location checks add no papers. Start a search or import a permitted edition.':'Check the coverage details. Try fewer terms or import a permitted source.'))
  }
  const visible=hits.filter(h=>matches(h,lane))
  for(const h of visible){
    const b=button('',()=>inspect(h,true))
    b.dataset.edition=h.edition
    const version=depositFacts(h)?.version||(production&&h.version!=='unspecified'?h.version:'')
    const kind=production&&h.kind?h.kind.replaceAll('-',' '):h.lane
    const origin=production?providerName(h.source):h.source
    b.append(el('small',kind+'  /  '+(h.date||'undated')),el('strong',h.title),el('span',[h.selected_file?'Local file · selected separately':origin,version?'Version '+version:'',production&&h.status==='unchecked'?'Status unchecked':h.status,h.study].filter(Boolean).join(' · ')))
    if(run.mode==='connected'){
      const scores=(run.observations||[]).filter(o=>o.edition===h.edition&&o.fields?.title_terms)
      if(scores.length)b.append(el('small',localize('Title words','Başlık sözcükleri')+' · '+scores.map(o=>[o.variant,o.fields.title_terms].filter(Boolean).join(' ')).join(', ')))
    }
    if(h.date_review)b.append(el('div','Date review · '+h.date_review,'warning'))
    $('list').append(b)
  }
  markSelection()
  if(production&&selected&&visible.length&&!visible.some(h=>h.edition===selected)){
    inspect(visible[0],false).catch(showError)
  }
}
function markSelection(){
  for(const b of $('list').children) if(b.dataset.edition)b.setAttribute('aria-pressed',String(b.dataset.edition===selected))
}
function savedPassageLabel(v) {
  const l=v.locator
  return ['Page '+l.page,l.table,l.row,l.column,'bytes '+l.utf8_bytes.join('–')].filter(Boolean).join(' · ')
}
function citationMatches(v,p,m){
  if(v.kind!=='evidence'||!v.confirmed||v.edition!==p.edition||m.id!==p.edition||
     v.sha256!==p.sha256||p.sha256!==m.sha256||v.original_sha256!==m.original||
     v.quote!==p.quote||v.quote_sha256!==p.quote_sha256||!p.locator||!v.locator)return false
  const fields=['section','paragraph','page','printed','utf8_bytes','box','glyphs']
  if(v.locator.boxes)fields.push('boxes')
  return fields.every(k=>JSON.stringify(v.locator[k])===JSON.stringify(p.locator[k]))
}
async function inspect(h,jump,evidenceID,target){
  const ticket=++inspection,snapshot=events
  selected=h.edition
  markSelection()
  if(!$('queue').hidden)renderQueue()
  const out=$('reader')
  out.replaceChildren(el('p','Opening edition…'))
  let result
  try{result=await request('editions/'+h.edition)}
  catch(e){
    if(ticket!==inspection)return
    out.replaceChildren(el('p','Edition unavailable. Check access and current rights.'),button('Retry edition',()=>inspect(h,jump,evidenceID,target)))
    throw e
  }
  if(ticket!==inspection)return
  const {edition:m,warning}=result
  const stopCitation=text=>{
    const message=el('p',text,'warning')
    message.setAttribute('role','alert')
    ++inspection
    out.replaceChildren(message,button('Reopen snapshot',()=>openRun(run.id)))
    if(jump)out.focus()
  }
  if(m.id!==h.edition)return stopCitation('The edition response changed. Reopen the snapshot and check its identity.')
  const prior=new Set(events.map(v=>v.prior).filter(Boolean))
  const related=events.filter(v=>v.edition===m.id&&!prior.has(v.id))
  let physicalPage=1,checkSelection
  if(production){
    const back=button('Back to results',()=>{
      const pick=$('list').querySelector('[aria-pressed=true]')||$('results')
      pick.focus();pick.scrollIntoView({block:'center'})
    })
    back.className='back-list'
    const facts=[providerName(m.source),m.kind?.replaceAll('-',' '),m.date,m.version&&m.version!=='unspecified'&&'Edition '+m.version,m.language]
    const head=row(el('small',facts.filter(Boolean).join(' · ')),button(readingLabel(m),()=>openDocument(m.id,physicalPage,checkSelection),true))
    head.classList.add('doc-head')
    out.replaceChildren(back,head,el('h2',m.title))
    if(warning!=='unchecked'||h.status!==warning)out.append(el('p','At search · '+h.status+'   /   Now · '+warning,'warning'))
    publicationActions(out,result)
  }else{
    out.replaceChildren(el('small',m.kind+'  /  edition '+m.version+'  /  '+(m.language||'unknown language')),el('h2',m.title))
    out.append(el('p','Snapshot status · '+h.status+'   /   Current · '+warning,warning==='unchecked'?'':'warning'))
  }
  if(h.matched_by)out.append(el('p','Matched by '+h.matched_by.replaceAll('_',' ')+' · '+(h.matched_date||'undated')+(h.matched_through?' through '+h.matched_through:'')))
  if(h.date_review)out.append(el('p','Date review · '+h.date_review,'warning'))
  if(!production&&(result.authors||result.subjects))out.append(detail('Indexed CSL fields',el('p','Authors · '+(result.authors?.join(' · ')||'missing')),el('p','Subjects · '+(result.subjects?.join(' · ')||'missing'))))
  if(h.lane==='discussion'&&['hn_search','hn_official'].includes(h.source)&&['simulation','context'].includes(run.mode))
    out.append(button('Preview thread context',()=>threadPreview('thread',m.native)))
  if(result.identifier_warning)out.append(el('p',result.identifier_warning,'warning'))
  if(m.doi&&!production)out.append(el('p','DOI · '+m.doi))
  const reviewHint=' · visual review required'
  const pdfNote=m.source==='local'&&m.media==='application/pdf'&&m.tool?.startsWith('PDFium ')&&m.note?.endsWith(reviewHint)
  if(m.note)out.append(el('p',pdfNote?'PDF extraction at import · '+m.note.slice(0,-reviewHint.length):m.note))
  savedAnnouncement(out,m)
  if(run.mode==='connected')scholarlyDetails(out,h,m)
  else academicDetails(out,h)
  editionCopy(out,h,m)
  depositDetails(out,h)
  productDetails(out,h)
  instituteDetails(out,h)
  feedDetails(out,h)
  hnDetails(out,h)
  stackDetails(out,h)
  projectDetails(out,h)
  if(m.abstract)out.append(el('h3',production?'Abstract':'Abstract only'),el('p',m.abstract))
  if(production&&!m.sha256&&m.abstract)out.append(el('p','No full text saved for this edition.'))
  if(events.issues.some(v=>v.edition===m.id)) {
    out.append(el('p','Citation check pending. Quotations and dependent findings for this edition are unavailable.','warning'),button('Inspect citation issue',showCitationIssues))
  }else if(m.sha256) {
    const citations=related.filter(v=>v.kind==='evidence')
    const saved=!target?.noCitation&&citations.find(v=>!evidenceID||v.id===evidenceID)
    if(citations.length>1||target?.noCitation&&citations.length){
      const jumpTo=citations.map(v=>{
        const b=button(savedPassageLabel(v),()=>inspect(h,true,v.id))
        b.setAttribute('aria-current',String(v.id===saved?.id))
        return b
      })
      out.append(detail('Saved passages · '+citations.length,...jumpTo))
    }
    if(evidenceID&&!saved)return stopCitation('This citation has changed. Reopen the snapshot and check its history.')
    const path='editions/'+m.id+'/passages?'
    let latestRead=0
    const read=async (params,sequence=++latestRead)=>{
      const p=await request(path+params)
      if(ticket!==inspection||sequence!==latestRead)return
      if(target&&!target.noCitation&&sequence===1&&(p.edition!==target.edition||p.sha256!==target.hash||p.quote_sha256!==target.quote))throw Error('Passage fingerprint changed.')
      const quote=el('blockquote')
      quote.append(el('mark',production?p.quote:'[ '+p.quote+' ]'))
      const verified=related.find(v=>(!evidenceID||v.id===evidenceID)&&citationMatches(v,p,m))
      if(evidenceID&&!verified&&sequence===1)return stopCitation('Citation no longer matches. Check the edition and current rights.')
      if(verified?.related_regions?.length){
        const checked=await request('evidence/'+encodeURIComponent(verified.id))
        if(ticket!==inspection||sequence!==latestRead)return
        if(checked.edition!==m.id||checked.quote_sha256!==verified.quote_sha256||JSON.stringify(checked.related_regions)!==JSON.stringify(verified.related_regions))return stopCitation('The related table regions changed. Reopen the snapshot.')
      }
      if(evidenceID&&sequence===1){
        // Check the saved review after fetching the passage. The same edition
        // can have several valid citations, and another tab may have edited one.
        let view
        try{view=await request('runs/'+run.id+'/review-state')}catch{}
        if(ticket!==inspection||sequence!==latestRead)return
        const current=view?.find(v=>v.id===evidenceID)
        if(!current||view.revision!==snapshot.revision||view.revision!==events.revision||
           view.some(v=>v.prior===evidenceID)||JSON.stringify(current)!==JSON.stringify(verified)){
          stopCitation(view?'The review changed. Reopen the snapshot and check the citation.':'The current review is unavailable. Check access before reopening.')
          return
        }
      }
      const label=el('small',verified?'Verified quotation · '+verified.reviewer:'Passage candidate')
      const heading=m.media==='application/pdf'?row(label,el('small',verified?'· this passage only':'· check the page before confirming')):label
      const loc=p.locator
      physicalPage=loc.page||1
      const surrounding=el('pre',(p.before||'')+p.quote+(p.after||''))
      const pageLabel=production&&m.media!=='application/pdf'?'':' · page '+loc.page
      span.replaceChildren(heading,quote,el('p',(loc.section||'Text')+' ¶'+loc.paragraph+pageLabel+' · bytes ['+loc.utf8_bytes.join(', ')+')'),
        detail('Source and quotation hashes',el('code',p.sha256+'\n'+p.quote_sha256)),production?detail('Surrounding text',surrounding):surrounding)
      if(loc.reading){
        const map=loc.reading
        const explanation=detail('Reading map · '+map.version,
          el('p','This spelling helps locate words. Verify the original quotation above. A joined word may be a hyphenated compound.'),
          el('p','Lookup spelling · '+map.text),
          el('p','Extracted spelling · '+p.quote.replaceAll('\u00ad','⟦soft hyphen⟧').replace(/\r\n?|\n/g,'↵')),
          el('p','UTF-8 offsets below start at zero within each excerpt.'))
        for(const change of map.changes)explanation.append(el('p',change.rule+' · original ['+change.raw.join(', ')+') → lookup ['+change.read.join(', ')+')'))
        span.append(explanation)
      }
      let confirm,region
      if(m.media==='application/pdf') {
        drawPassage(span,m,p,()=>ticket===inspection&&sequence===latestRead,()=>{if(confirm)confirm.disabled=false})
        if(loc.boxes?.length)span.append(el('p',loc.boxes.length+' highlighted regions. Compare each line and the reading order before confirming.','warning'))
        const table=detail('Table cell · describe a printed value',
          el('p','Copy the full single-line caption and labels, including the table number and unit. Confirm the sign against the page. Keep your own note separate from the exact printed footnote.'))
        for(const k of ['table','caption','row','column','unit','note','footnote']){
          const f=field(k==='note'?'Reviewer note':k==='footnote'?'Printed footnote (optional)':k)
          f.input.oninput=()=>{loc[k]=f.value}
          table.append(f.label)
        }
        const previous=related.filter(v=>v.kind==='evidence'&&v.locator.table&&v.locator.page!==loc.page)
        if(previous.length){
          region=field('Link another page region',[''])
          for(const other of previous)region.input.add(new Option(savedPassageLabel(other),other.id))
          table.append(region.label)
        }
        if(verified?.locator.table){
          const t=verified.locator
          span.append(el('h3',t.caption),el('p',[t.row,t.column,t.unit].join(' · ')),el('p','Reviewer note · '+t.note))
          if(t.footnote)span.append(el('p','Printed footnote · '+t.footnote))
          for(const ref of verified.related_regions||[]){
            const linked=citations.find(v=>v.id===ref)
            if(linked)span.append(button('Linked cell · '+savedPassageLabel(linked),()=>inspect(h,true,ref)))
            else span.append(el('p','A linked cell has been revised. Review its history before relying on this table.','warning'))
          }
        }else if(!verified)span.append(table)
        compareOtherPage(span,m,loc)
      }
      if(!verified){
        const scope=field('Scope for a cited summary (optional)')
        if(briefs)span.append(scope.label)
        confirm=button('I compared these words in context',async()=>{
          if(briefs&&new TextEncoder().encode(scope.value.trim()).length>256)throw Error('Keep the scope within 256 UTF-8 bytes.')
          const added=await request('evidence',{kind:'evidence',scope:briefs?scope.value.trim():undefined,run:run.id,edition:m.id,original_sha256:m.original,related_regions:region?.value?[region.value]:[],sha256:p.sha256,quote_sha256:p.quote_sha256,quote:p.quote,locator:p.locator,confirmed:true})
          await edited(h,added.id)
        })
        confirm.disabled=m.media==='application/pdf'
        span.append(confirm)
      }
    }
    const span=el('div')
    const section=field('Section heading'),a=field('Start byte'),z=field('End byte'),literal=field('Unique literal in this edition')
    const fold=field('Join line-end hyphens and expand ligatures for lookup')
    fold.input.type='checkbox'
    if(production){
      span.className='passage'
      checkSelection=async(start,end)=>{
        if(ticket!==inspection)return
        const sequence=++latestRead
        span.replaceChildren(el('p','Checking the selected words…'))
        try{
          await read(new URLSearchParams({start,end}),sequence)
        }catch(error){
          if(ticket===inspection&&sequence===latestRead)span.replaceChildren(el('p',error.message,'warning'))
        }
        if(span.isConnected)span.scrollIntoView({block:'center'})
      }
    }
    out.append(span,detail(production?'Find a passage':'Locate another passage',section.label,literal.label,fold.label,
      el('p','Use the complete word in the same case. For a repeated match, clear the text and enter the original byte range instead.'),
      row(a.label,z.label),button(production?'Show passage':'Inspect bytes',async()=>{
      if(literal.value&&(a.value||z.value))throw Error('Choose a literal or a byte range. Clear the other input first.')
      const sequence=++latestRead
      span.replaceChildren(el('p','Reading the requested passage…'))
      const params=new URLSearchParams({section:section.value})
      try{
        if(literal.value){
          const selection=await request('editions/'+m.id+'/locate',{literal:literal.value,fold_layout:fold.input.checked})
          if(ticket!==inspection||sequence!==latestRead)return
          params.set('start',selection.start);params.set('end',selection.end)
        }else{
          if(a.value)params.set('start',a.value)
          if(z.value)params.set('end',z.value)
        }
        await read(params,sequence)
      }catch(error){
        if(ticket!==inspection||sequence!==latestRead)return
        span.replaceChildren(el('p',error.message,'warning'))
      }
    })))
    if(target?.noCitation)span.append(el('p',target.topic?'Title match only. Check the date and surrounding discussion before interpreting it.':'This finding has no active body citation. Choose a saved passage or inspect the source separately.'))
    else if(production&&!target&&!saved){
      span.append(el('p','Read the document, then find a passage to check a quotation.'))
    }
    else try {await read(target?target.params:saved?'section='+encodeURIComponent(saved.locator.section||'')+'&start='+saved.locator.utf8_bytes[0]+'&end='+saved.locator.utf8_bytes[1]:['fixture','pmc','pmc_cloud'].includes(m.source)?'section=Results':'')} catch(e){
      if(ticket!==inspection)return
      if(evidenceID)return stopCitation('The cited passage is unavailable. '+e.message)
      span.append(el('p','Choose a shorter byte range. '+e.message))
    }
  } else if(!m.abstract)out.append(el('p','Metadata only · no permitted text attached.'))
  if(ticket!==inspection)return
  const actions=row(button('Record decision',()=>decision(h),true),button('Add interpretation',()=>editFinding(h,m)))
  actions.setAttribute('role','group')
  actions.setAttribute('aria-label','Edition actions')
  if(hits.length>1)actions.append(button('Review links',()=>recordLink(h)))
  if(!production||!profile.metadata_only)attachmentDetails(actions,m)
  out.append(el('hr'),actions)
  for(const v of related.filter(v=>v.kind==='claim'||v.kind==='decision'))out.append(el('h3',v.stance||v.action),el('p',[v.claim,v.reason,v.note].filter(Boolean).join(' ')))
  for(const v of related.filter(v=>v.kind==='notice')){
    out.append(el('p',[v.action,v.reporter,v.occurred||v.at].filter(Boolean).join(' · '),'warning'))
    if(v.link)out.append(el('code',v.link))
  }
  if(m.checked)out.append(el('p','Last status check · '+m.checked))
  out.append(detail('Status and rights',el('p','Edition ID · '+m.id),el('p','Current permission · '+m.rights.basis),el('p',m.rights.limits||''),
    ...(pdfNote?[el('p','PDF extraction · '+m.tool),el('p','Import note · '+m.note)]:[]),
    row(button('Record notice',()=>notice(m)),button('Review withdrawal',()=>withdraw(m)))))
  out.append(rankExplanation(h,m))
  if(ticket===inspection&&jump&&innerWidth<=760){
    out.focus()
    if(production)out.scrollIntoView({block:'start'})
  }
}
function rankExplanation(h,m){
  const info=detail('Why here?  ·  Provenance',el('p',[h.why,h.score,m.native,m.link,m.retrieved_at,m.rights.basis].filter(Boolean).join(' · ')))
  if(h.selected_file){
    info.append(el('p','Selected manually. This file received no search score and adds no ranked observation.'))
    return info
  }
  if(!run.recipe?.includes('candidates1')){
    info.append(el('code',JSON.stringify(h.votes||{})))
    return info
  }
  const match=h.local_score
  if(match){
    info.append(el('h3','This edition'),el('p',match.family_rank?'Matched '+(match.fields||[]).join(', ')+' · BM25 '+match.score:'No local term match'))
    if(match.absent?.length)info.append(el('p','Unavailable in the index · '+match.absent.join(', ')))
  }else info.append(el('p','Local field score unavailable. Check indexing rights and coverage.'))
  const votes=Object.entries(h.votes||{})
  info.append(el('h3','Family rank contributions'),el('p','Best rank per route in this lane. A lookup adds no separate vote. Other editions can supply a family match.'))
  for(const [route,rank] of votes)info.append(el('p',route+' · rank '+rank+' · 1 / (60 + '+rank+')'))
  if(!votes.length)info.append(el('p','No ranked observations'))
  const family=hits.filter(item=>item.family===h.family&&item.lane===h.lane)
  info.append(el('h3','Compare original fields'))
  for(const item of family){
    for(const obs of run.observations?.filter(o=>o.edition===item.edition)||[]){
      const title=[obs.provider,item.title,obs.variant,obs.rank?'rank '+obs.rank:obs.rank_reason].filter(Boolean).join(' · ')
      const part=detail(title,el('p',[item.edition,obs.native,obs.captured,obs.time_basis,obs.date_precision,obs.adapter].filter(Boolean).join(' · ')))
      for(const [key,a] of Object.entries(obs.assertions||{}))
        part.append(el('strong',key),el('p',a.raw||a.omission||'absent'),...(a.normalized&&a.raw!==a.normalized?[el('p','Normalized · '+a.normalized)]:[]),el('code',[a.path,a.transform,a.confidence].filter(Boolean).join(' · ')))
      if(item.edition!==h.edition)part.append(button('Inspect this edition',()=>inspect(item,true)))
      info.append(part)
    }
  }
  return info
}
function showOriginalLists(){
  const byID=new Map(hits.map(h=>[h.edition,h]))
  const groups=new Map()
  for(const o of run.observations||[]){
    const item=byID.get(o.edition)
    if(!item)continue
    const key=[o.provider,o.variant,o.rank?'provider order':o.rank_reason||'lookup'].filter(Boolean).join(' · ')
    if(!groups.has(key))groups.set(key,[])
    groups.get(key).push({item,rank:o.rank||0})
  }
  for(const item of hits){
    const rank=item.local_score?.family_rank
    if(!rank)continue
    const key='local · '+item.lane+' · family order'
    if(!groups.has(key))groups.set(key,[])
    groups.get(key).push({item,rank})
  }
  panel('Original result lists',el('p','Rows reflect returned order before fusion. Different variants can include the same record. Local family ranks use only the permitted candidates.'))
  for(const [name,items] of groups){
    const list=detail(name+' · '+quantity(items.length,'record'))
    for(const {rank,item} of items.sort((a,b)=>a.rank-b.rank))
      list.append(row(button((rank?'#'+rank:'Unranked')+' · '+item.title,()=>{
        $('modal').close()
        filterLane('all')
        return inspect(item,true)
      })))
    $('panel').append(list)
  }
}
function decision(h) {
  const stage=field('Stage',['title','full text']),choice=field('Decision',['uncertain','include','exclude','awaiting text'])
  const reason=field('Reason',['','wrong setting','wrong outcome','simulation only','other']),note=field('Details','textarea')
  const previous=()=>events.filter(v=>v.kind==='decision'&&v.reviewer==='owner'&&v.run===run.id&&v.edition===h.edition&&v.stage===stage.value).at(-1)
  const current=el('p')
  stage.input.onchange=()=>{
    const prior=previous()
    current.textContent=prior?'Current '+stage.value+' decision · '+[prior.action,prior.reason,prior.note].filter(Boolean).join(' · '):'No decision yet for this stage.'
  }
  stage.input.onchange()
  panel('Screening',el('h2',h.title),stage.label,current,choice.label,reason.label,note.label,button('Save decision',async()=>{
    await request('decisions',{run:run.id,edition:h.edition,stage:stage.value,action:choice.value,reason:reason.value,note:note.value,rule:String(run.revision),prior:previous()?.id})
    await edited(h)
  },true))
}
async function edited(h,evidenceID,target) {
  $('modal').close()
  const ticket=navigation
  const reviews=await request('runs/'+run.id+'/review-state')
  if(ticket!==navigation)return
  setReviewState(reviews)
  await inspect(h,false,evidenceID,target)
}
let queueFilter='All records'
function closeQueue(){
  $('review').setAttribute('aria-pressed','false')
  $('queue').hidden=true
  $('queue').replaceChildren()
  $('lanes').hidden=$('list').hidden=false
  queueFilter='All records'
}

function renderQueue(){
  const view=$('queue')
  const history=new Map()
  const superseded=new Set(events.map(v=>v.prior).filter(Boolean))
  for(const v of events) {
    if(superseded.has(v.id)||v.blind||!v.edition||!['claim','decision'].includes(v.kind))continue
    if(!history.has(v.edition))history.set(v.edition,[])
    history.get(v.edition).push(v)
  }
  const rows=hits.map(h=>{
    const saved=history.get(h.edition)||[]
    const choice=saved.filter(v=>v.kind==='decision'&&v.run===run.id&&v.reviewer==='owner').at(-1)
    const earlier=saved.filter(v=>v.kind==='decision'&&v.run!==run.id).at(-1)
    const claims=saved.filter(v=>v.kind==='claim')
    const adverse=claims.filter(v=>['abstract only','mixed','challenges'].includes(v.stance))
    return {h,choice,earlier,claims,adverse}
  })
  const reviewed=rows.filter(x=>x.choice).length
  const filters=field('Show',['All records','No decision yet','Awaiting text','Excluded','Findings to compare'])
  filters.input.value=queueFilter
  filters.input.onchange=()=>{queueFilter=filters.value;renderQueue();view.querySelector('select').focus()}
  const back=button('Back to results',()=>{closeQueue();$('review').focus()})
  const top=row(el('small','Screening queue'),back)
  top.classList.add('between')
  view.replaceChildren(top,el('h2',reviewed+' of '+rows.length+' reviewed'),el('p','Your decisions for this snapshot · rule '+run.revision+'. Earlier decisions stay separate.'),filters.label)
  const visible=rows.filter(x=>queueFilter==='All records'||
    queueFilter==='No decision yet'&&!x.choice||
    queueFilter==='Awaiting text'&&x.choice?.action==='awaiting text'||
    queueFilter==='Excluded'&&x.choice?.action==='exclude'||
    queueFilter==='Findings to compare'&&x.adverse.length)
  const priority=x=>x.h.edition===selected?0:x.adverse.length?1:x.earlier?2:3
  visible.sort((a,b)=>priority(a)-priority(b))
  if(!visible.length)view.append(el('p','No records match this filter.'))
  for(const {h,choice,earlier,claims,adverse} of visible){
    const current=h.edition===selected
    const entry=el('section',undefined,current?'queue-row current':'queue-row')
    entry.append(el('small',[current?'Selected edition':h.lane,choice?.action||'Awaiting decision'].join(' · ')))
    entry.append(el('h3',h.title))
    if(choice)entry.append(el('p',[choice.stage,choice.reason,choice.note].filter(Boolean).join(' · ')))
    if(earlier)entry.append(el('p',['Earlier snapshot',earlier.action,earlier.reason].filter(Boolean).join(' · ')))
    for(const v of adverse.length?adverse:claims.slice(-1)){
      const finding=el('div',undefined,'queue-finding')
      finding.append(el('small',(v.form||'interpretation')+' · '+v.stance),el('p',v.claim),el('p',v.reason))
      entry.append(finding)
    }
    const actions=row()
    if(!current)actions.append(button('Inspect edition',async()=>{await inspect(h,true);$('reader').focus()}))
    else if(innerWidth<760)actions.append(button('Read source',()=>$('reader').focus()))
    actions.append(button(choice?'Revise decision':'Decide',()=>decision(h),current))
    entry.append(actions)
    view.append(entry)
  }
}
$('review').onclick=act(()=>{
  if(!$('queue').hidden){closeQueue();return}
  $('review').setAttribute('aria-pressed','true')
  $('lanes').hidden=$('list').hidden=true
  $('queue').hidden=false
  renderQueue()
  $('queue').focus({preventScroll:true})
  $('results').scrollIntoView({block:'start'})
})
let changeRequest=0
async function changes(baseline){
  const ticket=navigation,view=++changeRequest
  const versions=[...$('runs').options].filter(o=>o.value!==run.id)
  const base=typeof baseline==='string'?baseline:run.base||versions[0]?.value
  if(!base)return
  const diff=await request('runs/'+run.id+'/diff?base='+encodeURIComponent(base))
  if(ticket!==navigation||view!==changeRequest)return
  const selection=field('Compare with',[])
  if(run.base&&!versions.some(o=>o.value===run.base))versions.push(new Option('Previous snapshot',run.base))
  for(const o of versions)selection.input.add(new Option(o.text,o.value))
  selection.input.value=base
  selection.label.classList.add('baseline-label')
  selection.input.onchange=act(()=>changes(selection.value))
  panel('Change inbox',el('h2',base===run.base?'Since the previous snapshot':'Compared with the selected snapshot'),row(selection.label,button('Compare passages',()=>comparePassages(base))))
  if(base!==run.base)$('panel').append(el('p','This compares two selected snapshots directly. Check their dates and coverage before interpreting differences.'))
  if(!diff.length)$('panel').append(el('p','No observed differences in these saved results.'))
  const priority=['coverage gap','coverage recovered','retracted','concern','corrected','withdrawn','revoked','deleted','superseded','changed','new publication','older newly found','new edition','new dataset version']
  const order=x=>priority.includes(x.kind)?priority.indexOf(x.kind):priority.length
  diff.sort((a,b)=>order(a)-order(b))
  const more=detail('')
  let shown=0
  for(const v of diff){
    const gap=v.kind==='coverage gap'
    const c=v.kind.startsWith('coverage ')?run.sources.find(x=>x.source===v.family):null
    const h=hits.find(x=>x.edition===v.edition)
    const entry=el('section',undefined,'change'+(gap?' missing':''))
    const title=v.kind==='older newly found'?'Previously missed · older report':v.kind
    const heading=row(el('small',title),el('span',h?.date||c?.source||'','sub'))
    heading.classList.add('between')
    entry.append(heading)
    const transition=[v.from,v.to].filter(Boolean).join(' → ')
    if(c){
      entry.append(el('strong',transition))
      if(gap)entry.append(el('p',[(c.from&&c.to)?c.from.slice(0,10)+' to '+c.to.slice(0,10):'Interval incomplete','No negative conclusion. Resume from the last successful check.'].join(' · ')))
    }else if(h){
      entry.append(inspectLink(h.edition))
      if(v.from&&v.from!==v.to)entry.append(el('span',transition,'sub'))
    }else if(v.family||transition)entry.append(el('p',[v.family,transition].filter(Boolean).join(' · ')))
    if(shown<4||order(v)<9){$('panel').append(entry);shown++}
    else more.append(entry)
  }
  if(diff.length>shown){
    more.querySelector('summary').textContent='Show '+quantity(diff.length-shown,'more change')
    $('panel').append(more)
  }
}
$('changes').onclick=act(changes)
$('export').onclick=act(async()=>{
  const {revision}=await request('session')
  const snapshot=run.id
  const direct=async audience=>{
    const path='runs/'+snapshot+'/stream'
    const query='?revision='+revision+'&audience='+audience
    const x=await request(path+'-preview'+query)
    panel('Read-only export',el('h2',audience==='share'?'Redacted handoff':'Private local bundle'),
      el('p','No new library record. Save the file and expected digest separately, outside the study directory.'),
      el('p','Snapshot '+snapshot+' · review revision '+revision),el('code',x.digest),
      el('p',x.omissions?.join(' · ')||'Includes private strategy and review notes.'),
      button('Verify and download',async()=>{
        const response=await fetch('/v1/'+path+query,{headers:{'If-Match':'"'+x.digest+'"'},cache:'no-store',redirect:'error'})
        if(!response.ok)throw Error('Access, evidence or permissions changed. Reopen the preview.')
        const data=await response.arrayBuffer()
        const computed=[...new Uint8Array(await crypto.subtle.digest('SHA-256',data))].map(n=>n.toString(16).padStart(2,'0')).join('')
        if(computed!==x.digest)throw Error('Integrity check failed. No file saved.')
        const a=el('a')
        const url=URL.createObjectURL(new Blob([data],{type:'application/json'}))
        a.href=url
        a.download='evidence.json'
        a.click()
        setTimeout(()=>URL.revokeObjectURL(url),30000)
      },true),button('Change audience',choose))
  }
  const preview=async audience=>{
    let x
    try{x=await request('exports',{run:snapshot,revision,audience})}
    catch(error){if(error.status===507)return direct(audience);throw error}
    panel('Export preview',el('h2',audience==='share'?'Redacted handoff':'Private local bundle'),el('p','Snapshot '+run.id+' · review revision '+revision),el('code',x.digest),el('p',x.omissions?.join(' · ')||'This includes private strategy and review notes.'),
      button('Confirm and download',async()=>{
        await request('exports/'+x.id+'/confirm',{digest:x.digest})
        const a=el('a');a.href='/v1/exports/'+x.id;a.download='evidence.json';a.click()
      },true),button('Change audience',choose))
  }
  function choose(){
    panel('Export',el('h2','Choose an audience'),
      row(button('Local bundle',()=>preview('local')),button('Redacted handoff',()=>preview('share'))),
      el('h3','Without a library write'),el('p','Also available at the storage limit. The browser verifies the digest before saving.'),
      row(button('Stream local bundle',()=>direct('local')),button('Stream redacted handoff',()=>direct('share'))),
      bibliographyOptions(snapshot,revision,choose))
  }
  choose()
})
if(!production)$('add').onclick=act(()=>{
  const file=field('Local file'),format=field('Format',['text','csl','pdf','bibtex','ris']),title=field('Title'),version=field('Edition'),basis=field('Permission basis'),language=field('Language',['en','tr'])
  file.input.type='file'
  const check=field('I may retain, display and index this file locally.');check.input.type='checkbox'
  const lab=field('I have permission to share this record with local reviewers.');lab.input.type='checkbox'
  const host=field('I may retain this material on a private host.');host.input.type='checkbox'
  const quote=field('I may export excerpts locally.');quote.input.type='checkbox'
  panel('Import',el('h2','Attach a permitted source'),file.label,format.label,title.label,version.label,language.label,basis.label,check.label,quote.label,lab.label,host.label,
    ...(announcements?[button('Add an announcement',announcementForm)]:[]),
    button('Import notice CSV',noticeImport),button('Import to library',async()=>{
      if(!check.input.checked||!file.input.files.length||!basis.value)throw Error('Choose a file and confirm your permission.')
      const body=new FormData()
      body.set('metadata',JSON.stringify({title:title.value,format:format.value,version:version.value,language:language.value,rights:{basis:basis.value,display:true,retain:true,index:true,quote:quote.input.checked,lab:lab.input.checked,host:host.input.checked}}))
      body.set('file',file.input.files[0],'source')
      const x=await request('imports',body)
      $('modal').close()
      $('message').textContent=x.count+' imported. Search or refresh to see the new source.'
    },true))
})
if(!production)$('settings').onclick=act(async()=>{
  await providers()
})
async function providers(){
  if(production){await dismissPanel();return preferences()}
  const x=await request('owner/providers')
  panel('Settings → Providers',el('h2',x.profiles.network==='off'?'Local only':'Manual connections enabled'),el('p','No payable provider spend. No persistent credentials. The operator of this installation can inspect server memory, including any value submitted here. Use anonymous profiles or your own machine.'),
    el('p',!x.history_available?'Provider usage could not be verified. Provider requests are paused. Check the clock and data volume. Keep the original library and restore a verified backup to a new directory if needed.':'Remaining today · '+x.ledger.remaining.daily+' attempts · '+x.ledger.remaining.daily_bytes+' decoded bytes. Resets '+x.ledger.reset),
    el('p',x.backup))
  if(!x.operations_available)$('panel').append(el('p','Operator status unavailable. Check integrity before scheduling work.','warning'))
  else showOperations(x)
  if(!x.history_available)return
  $('panel').append(row(button(localize('Connections and inputs','Bağlantılar ve girdiler'),connections),button(localize('Application access','Uygulama erişimi'),()=>authorizeApp())))
  if(run)$('panel').append(button('Snapshot access',()=>manageReaders(x.lab)))
  providerControls(x)
}
if(!production)$('locale').onclick=act(async()=>{
  language=language==='en'?'tr':'en'
  document.documentElement.lang=language
  if($('first-search'))$('first-search').textContent=firstSearchHint()
  for(const [id,en,tr] of [['public-search','Search sources','Kaynaklarda ara'],['simulate','Simulate discovery','Keşfi simüle et'],['updates','Updates','Güncellemeler'],['calendar','Calendar','Takvim'],['close','Close','Kapat'],['locale','Türkçe','English'],['submit','Search locally','Yerel ara'],['new','New question','Yeni soru'],['sample','Open synthetic study','Örnek çalışmayı aç'],['library','Library','Kütüphane'],['settings','Settings','Ayarlar'],['add','Import','İçe aktar'],['logout','Sign out','Çıkış'],['refresh','Refresh locally','Yerel yenile'],['findings','Findings','Bulgular'],['review','Screening','Eleme'],['changes','Changes','Değişiklikler'],['export','Export','Dışa aktar']]) $(id).textContent=language==='en'?en:tr
  $('heading').textContent=question?(language==='tr'&&question.turkish?question.turkish:question.original):(language==='tr'?'Neyi araştırıyorsunuz?':'What are you investigating?')
})
async function signInHelp(){
  const info=await request('info')
  if(info.authentication==='ed25519'){
    $('login-help').replaceChildren('Use owner-code with this trusted origin and challenge. Paste the signature below. Never enter your signing seed. ',el('code',info.origin+' '+info.challenge))
  }
}
start().catch(()=>{ $('code').focus();signInHelp().catch(()=>{}) })
function showOperations(x){
  const v=x.operations,u=x.storage,wrap=$('panel')
  const notices=[]
  if(v.BackupDue)notices.push(v.LastCopy?'The last recorded offline copy is at least 24 hours old.':'No completed offline copy is recorded.')
  if(u.DiskCapacity>0&&u.Free/u.DiskCapacity<0.2)notices.push('Less than 20% of the data filesystem is free.')
  if(u.Free-u.Pending<u.Floor)notices.push('The disk reserve is at risk. Growth is blocked.')
  if(v.Interrupted||v.Unsettled>x.pending_requests)notices.push('Interrupted work needs review before retrying.')
  const lines=[]
  for(const [id,a] of Object.entries(v.Sources||{})){
    if(a.Throttles>=2)notices.push(id+' returned repeated rate limits.')
    const age=a.LastSuccess?Math.floor(a.SinceSuccessSeconds/60)+' min since a completed check':'no completed check'
    lines.push(el('p',id+' · '+age+' · '+a.Starts+' starts · '+a.OpenGaps+' open gaps · '+quantity(a.Throttles,'throttle')+' · '+quantity(a.ParserFailures,'parse or import failure')+' · '+quantity(a.StaleChecks,'stale check')+' · '+quantity(a.Omitted,'omitted row')))
  }
  if(notices.length)wrap.append(el('p',notices.join(' '),'warning'))
  wrap.append(detail('Operator status',
    el('p',v.LastCopy?'Last offline copy · '+v.LastCopy+' · '+v.BackupAgeHours+' h ago. Verify protection and restore separately.':'Make a separate, encrypted offline backup before an upgrade.'),
    el('p',v.Jobs+' queued or running jobs · '+x.pending_requests+' requests in progress · '+v.Interrupted+' interrupted · '+v.Scheduled+' active simulated schedules · '+v.RunningSteps+' active steps'),
    el('p',(v.Truncated?'Only the newest ':'Reviewed ')+v.RunsReviewed+' snapshots. Times refer to saved checks. '+(v.OldestGap?'Oldest open gap in view · '+v.OldestGap:'No open gaps recorded in this view.')),
    ...lines))
}
function providerControls(x,wrap=$('panel')){
  const usage=x.storage
  const amount=n=>n.toLocaleString()+' bytes'
  if(usage.Pressure!=='normal')wrap.append(el('p','Storage · '+usage.Pressure+' · '+amount(usage.Saved)+' including reservations. Saved research stays protected. Stream a copy from Export.','warning'))
  wrap.append(detail('Storage · '+usage.Pressure,
    el('p',x.profile.version+' · '+amount(usage.Saved)+' saved or reserved. '+amount(usage.WritableHeadroom)+' above the disk floor.'),
    el('p','Eligible cache · '+amount(x.profile.cache)+' or '+x.profile.cache_hours+' hours. Diagnostics · '+amount(x.profile.log_bytes)+' or '+x.profile.log_hours+' hours. The earlier limit applies.'),
    detail('Allocated bytes and pending work',...Object.entries(usage).filter(([,v])=>typeof v==='number').map(([k,v])=>el('p',k.replace(/[a-z][A-Z]/g,m=>m[0]+' '+m[1].toLowerCase())+' · '+v.toLocaleString()))),
    button('Preview cleanup',async()=>{
      const plan=await request('owner/cleanup',{})
      panel('Eligible temporary files',el('h2',amount(plan.Recoverable)+' eligible'),
        el('p',amount(plan.Saved)+' saved or reserved. '+plan.Excluded+' other temporary entries excluded.'),
        el('p','Protected · '+plan.Protected.join(', ')))
      for(const [name,n] of Object.entries(plan.ByClass))$('panel').append(el('h3',name+' · '+amount(n)))
      if(plan.Items?.length){
        $('panel').append(detail('Eligibility by age and class',...plan.Items.map(item=>el('p',item.Class+' · '+amount(item.Bytes)+' · '+item.Reason+' · modified '+new Date(item.Modified/1000000).toISOString()))))
        $('panel').append(button('Confirm cleanup',async()=>{
          const result=await request('owner/cleanup',{confirm:plan.Digest})
          panel('Cleanup result',el('h2',amount(result.Reclaimed)+' removed'),el('p',result.Removed+' eligible files removed. '+result.Failures+' failed. Saved records remain protected.'),button('Return to providers',providers))
        }))
      }
    })))
  const edits=[]
  const fields=el('div',undefined,'fields')
  for(const [key,value] of Object.entries(x.ledger.limits)){
    const f=field(key.replaceAll('_',' '))
    f.input.type='number';f.input.min=0;f.input.value=value
    fields.append(f.label);edits.push([key,f])
  }
  const limits=async (values,reset=false)=>{
    const plan=await request('owner/limits',{limits:values,reset})
    panel('Review limits',el('h2',reset?'Restore installation preferences':'Check your limits'),
      el('p',plan.reason),el('p',reset?'This cancels pending grants and revokes '+plan.revoke_schedules+' schedules. Startup permissions stay unchanged. Use Disconnect separately to erase a session value.':'A lower ceiling may stop an active search.'),
      detail('Current and proposed values',el('pre',JSON.stringify(plan,null,2))),button('Confirm limits',async()=>{
      await request('owner/limits',{limits:values,reset,confirm:plan.digest})
      await providers()
    },true))
  }
  wrap.append(detail('Installation limits · bytes and counts',fields,
    row(button('Preview preferences',()=>limits(Object.fromEntries(edits.map(([k,f])=>[k,Number(f.value)])))),
      button('Preview defaults',()=>limits({attempts:48,bytes:12582912,daily:144,daily_bytes:37748736,downloads:2,file_bytes:26214400,credits:500},true)))))
  if(production)return
  const access=field('Synthetic profile',['openalex','crossref_polite']),secret=field('Test value · fixture- followed by at least 8 characters')
  secret.input.type='password';secret.input.autocomplete='off';secret.input.maxLength=100;secret.input.spellcheck=false
  access.input.onchange=()=>{secret.input.value=''}
  const bound=x.binding
  const controls=row(button(bound.configured?'Replace':'Add test value',async()=>{
    let pending
    try{
      pending=fetch('/v1/owner/provider-bindings',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF':csrf},
        body:JSON.stringify({provider:access.value,operation:crypto.randomUUID(),handle:bound.handle,value:secret.value}),
        cache:'no-store',redirect:'error'})
    }finally{secret.input.value=''}
    const res=await pending
    if(!res.ok)throw Error('Rejected. Use synthetic values only. Reopen settings if your session changed.')
    await providers()
  }))
  if(bound.configured){
    access.input.value=bound.provider
    const args={provider:bound.provider,handle:bound.handle}
    controls.append(button('Preview test',async()=>{
      const plan=await request('owner/provider-test',{...args,operation:crypto.randomUUID()})
      if(!plan.attempts){
        panel('Simulated test blocked',el('h2',plan.destination),el('p','No request permitted · '+plan.forecast.stop+'. No external requests.'),
          button('Return to settings',providers))
        return
      }
      panel('Confirm one simulated request',el('h2',plan.operation+' · '+plan.probe),
        el('p',plan.destination+' · '+plan.private_field+' · 1 attempt · '+plan.bytes+' bytes maximum · '+plan.units+' units · zero payable spend'),
        el('p',plan.automatic_attempts_left+' test or background attempts and '+plan.automatic_bytes_left+' bytes remaining. Resets '+plan.reset+'. No external requests.'),
        el('p',plan.forecast.spacing_ms+' ms between starts · earliest '+plan.forecast.earliest+' · preview expires '+plan.expires+'.'),
        detail('Installation limits',el('pre',JSON.stringify(plan.limits,null,2))),
      button('Confirm test',async()=>{
        const result=await request('owner/provider-test',{...args,confirm:plan.confirm,operation:crypto.randomUUID()})
        panel('Simulated result',el('p',result.status+' · '+result.attempts+(result.attempts===1?' attempt · ':' attempts · ')+result.authentication))
      },true))
    }),button('Disconnect',async()=>{
      await request('owner/provider-bindings',{...args,operation:crypto.randomUUID()},'DELETE')
      await providers()
    }))
  }
  const testPanel=detail('Session test · '+(bound.configured?'configured until '+bound.expires:'none configured'),
    el('p','Never enter real credentials. This simulator accepts test values only. OpenAlex uses a simulated bearer header. The Crossref polite pool uses a contact header. Values expire after 15 minutes or on sign-out. A privileged operator can read runtime memory.'),el('p','Disconnect erases the local value. Revoke or rotate any exposed key in OpenAlex account settings. For Crossref, stop sending the address and contact the provider about earlier records. A sent request cannot be recalled.'),access.label,secret.label,controls)
  testPanel.ontoggle=()=>{if(!testPanel.open)secret.input.value=''}
  const manualNetwork=x.profiles.network!=='off'
  if(!manualNetwork)wrap.append(testPanel)
  const cached=Object.values(x.metadata_cache||{}).reduce((n,v)=>n+v.entries,0)
  if(cached)wrap.append(button('Inspect temporary pages',async()=>{
    const plan=await request('owner/cache',{})
    panel('Temporary pages',el('h2',quantity(plan.entries,'cached page')),el('p',plan.bytes+' accounted bytes in memory. Discarding these pages preserves saved observations, decisions, evidence and request receipts.'),
      button('Discard temporary pages',async()=>{await request('owner/cache',{confirm:plan.digest});await providers()}),button('Back to settings',providers))
  }))
  wrap.append(el('h3','Source policies'),el('p',manualNetwork?'See Connections and inputs for enabled operations. These limits also apply to manual connections. Shared IP capacity and undocumented resets are unknown.':'All live routes are off. Source controls apply to authored simulations and optional local imports. Provider balances, shared IP capacity and undocumented resets are unknown. Temporary reuse is optional per simulation. No raw response bodies are stored.'),
    el('p','Remaining for tests and scheduled simulations · '+x.ledger.automatic_attempts_left+' attempts · '+x.ledger.automatic_bytes_left+' bytes. Confirmed file slots left · '+x.ledger.remaining.downloads+' · '+x.ledger.file_bytes_left+' bytes.'))
  for(const p of x.profiles.sources){
    const usage=x.ledger.sources?.[p.id]||{}
    const host=x.ledger.hosts?.[p.host]||{}
    const operator=x.ledger.operator?.routes?.[p.id]||{}
    const choice=x.ledger.preferences?.[p.id]||{}
    const info=x.profiles.operations[p.id]
    const notes=info.review_notes
    const temporary=x.metadata_cache?.[p.id]
    const manual=p.access==='manual'&&info.operations.some(o=>o.name==='link'&&o.state==='manual')
    const local=p.id==='notice_csv'||manual
    const available=manual?announcements:info.operations.some(o=>o.fixture)
    const policies=info.operations.map(o=>{
      const v=o.limits
      const name=o.name+' · '+(o.fixture&&!local?(manualNetwork?'see connection status':'synthetic only'):o.state)
      if(!v)return el('p',name+' · '+o.reason)
      const ms=p.id==='crossref_polite'?x.effective_spacing_ms[p.id]:Math.max(v.spacing_ms,x.effective_spacing_ms[p.id])
      const cap=Math.min(v.route_cap,v.pool_cap,operator.per_run||Infinity)
      const daily=Math.max(0,(operator.daily||Infinity)-(usage.Attempts||0)-(usage.Files||0))
      const left=x.ledger.remaining
      const bytes=Math.min(v.decoded_bytes,operator.bytes||Infinity,v.confirmed_file?Math.min(left.file_bytes,x.ledger.file_bytes_left):Math.min(left.bytes,left.daily_bytes))
      const starts=operator.disabled||choice.disabled||host.Blocked||!bytes?0:Math.min(cap,daily,v.fresh_minute_starts,1+Math.floor(55000/ms),v.confirmed_file?left.downloads:Math.min(left.attempts,left.daily))
      return detail(name,el('p',o.reason),
        el('p',cap+' per run · '+v.pool+' pool of '+v.pool_cap+' · '+ms+' ms between starts · '+v.host_concurrency+' at a time per host'),
        el('p',v.fresh_minute_starts+' starts in a fresh minute · up to '+starts+' with current preferences and counts. Credit, byte, spacing and cooldown checks can block a start.'),
        el('p',v.timeout_ms+' ms maximum · '+v.wire_bytes+' wire bytes · up to '+bytes+' decoded bytes left for one response · '+v.included_units+' included units per attempt'))
    })
    const stop=field(manual?'Block '+p.id+' link intake':local?'Block local notice CSV import':'Block '+p.id+' simulations')
    stop.input.type='checkbox'
    stop.input.checked=Boolean(choice.disabled||operator.disabled)
    stop.input.disabled=Boolean(operator.disabled)
    const rate=field(p.id+' requested starts per second · 0 uses default')
    rate.input.type='number';rate.input.min=0;rate.input.step='any'
    rate.input.value=choice.spacing_ms?1000/choice.spacing_ms:0
    const review=button('Review '+p.id+' limit',async()=>{
      const input={provider:p.id,rate:Number(rate.value),disabled:stop.input.checked}
      const v=await request('owner/source-limits',input)
      panel('Review source limit',el('h2',p.id),el('p',v.local?(manual?'Manual link intake':'CSV import'):'Requested '+v.requested_per_second+'/s · effective '+v.effective_per_second+'/s · '+v.minimum_spacing_ms+' ms spacing'),el('p',v.reason),
        el('p',v.disabled?'Operation blocked':'Use still requires explicit confirmation'),
        button('Apply source limit',async()=>{await request('owner/source-limits',{...input,confirm:v.digest});await providers()},true))
    })
    wrap.append(detail(p.id+' · '+p.access+(local&&available?(stop.input.checked?' · blocked':manual?' · local links':' · manual'):' · off'),
      el('p',p.host+' · '+p.operations.join(', ')+' · '+p.clock),
      el('p',p.ceiling+' · '+p.condition),el('p',p.fields+' · '+p.retention+' · fallback '+p.fallback),
      el('p',p.reviewer+' · '+p.review+' to '+p.expires),
      el('p',temporary?quantity(temporary.entries,'cached page')+' · oldest '+temporary.oldest_seconds+'s · '+temporary.bytes+' accounted bytes in memory':'Not cached'),
      detail('Origin and terms',el('p',notes.area+' · '+notes.language),el('p',notes.grammar),el('p',notes.evidence),el('p',notes.credit),
        el('p',notes.upstream_allowance+' · reset '+notes.upstream_reset+' · default response cache '+notes.cache),
        ...notes.references.map(link=>el('p',link))),
      el('p',(usage.Attempts||0)+' metadata requests · '+(usage.Bytes||0)+' bytes · '+(usage.Credits||0)+' included units · '+(usage.Files||0)+' files. Last host status · '+(host.LastStatus||'unknown')+' · in flight '+Number(Boolean(host.Active))),
      el('p',host.Blocked?'Host paused':host.Pause?'Cooldown boundary '+new Date(host.Pause).toISOString():'No recorded cooldown'),
      ...(host.RequestsLeft!=null?[el('p','Upstream estimate · '+host.RequestsLeft+' requests left · recheck '+new Date(host.RequestsReset).toISOString())]:[]),
      ...(host.Remaining!=null?[el('p','Reported included balance · '+host.Remaining+' units'+(host.Reset?' · reset '+new Date(host.Reset).toISOString():''))]:[]),
      ...(host.Recovering?[el('p','Recovery pending · one newly authorized attempt, with no automatic retry.')]:[]),
      el('p',p.attribution+' · '+info.retention_rule),...policies,
      ...(manual&&!available?[el('p','Start a local server with --announcements for owner-entered links. No post is fetched.')]:[]),
      ...(available?(local?[stop.label,review]:[rate.label,stop.label,review]):[])))
  }
}
if(!production)$('simulate').onclick=act(async()=>discoveryPicker(await request('providers')))

function manageReaders(lab) {
  const role=field('Access level',lab?['client','reader','reviewer','adjudicator','operator']:['client'])
  const alias=field('Local alias for a lab role')
  alias.input.autocomplete='off'
  alias.label.hidden=!lab
  const text=field('Allow selected passage reads')
  text.input.type='checkbox'
  const actor=field('Actor to revoke')
  const issue=button('Issue short-lived token',async()=>{
    const v=await request('owner/clients',{role:role.value,alias:alias.value,passages:text.input.checked,run:run.id})
    const secret=field('One-time display · copy privately')
    secret.input.readOnly=true
    secret.input.autocomplete='off'
    secret.input.value=v.token
    secret.input.type='password'
    secret.input.onfocus=()=>secret.input.select()
    const revoke=button('Revoke now',async()=>{
      await request('owner/revoke-client',{actor:v.actor})
      secret.input.value=''
      panel('Snapshot access',el('h2','Access revoked'))
    })
    panel('Snapshot access',el('h2',v.role+' · '+v.run),el('p','Actor '+v.actor),el('p','Expires '+v.expires),secret.label,
      el('p','Use a separate private window. The holder can read this snapshot until expiry or revocation. A server restart ends all sessions.'),revoke)
  },true)
  panel('Snapshot access',el('h2','Share access to '+run.id),
    el('p','A token is scoped to one snapshot for 15 minutes. Private-only records prevent sharing. Keep tokens out of URLs, chat and issue reports.'),
    role.label,alias.label,text.label,issue,el('hr'),actor.label,button('Revoke actor',async()=>{
      await request('owner/revoke-client',{actor:actor.value})
      panel('Snapshot access',el('h2','Revocation request processed'))
    }))
}
let access=''

// A same-origin tab can clear its view immediately. Do not put IDs,
// account state, queries or document data in a notification or storage.
let accessUpdates
try{accessUpdates=new BroadcastChannel('lite-scholar-view')}catch{}
function resetVisibleResearch(){
  eraseInputs(document)
  if(production){resetDesk();$('heading').textContent='';$('desk').replaceChildren()}
  if($('modal').open)$('modal').close()
  $('panel').replaceChildren()
  $('panelTitle').textContent=$('error').textContent=''
  resetReading()
  $('tools').hidden=true
  $('mode').textContent='Access changed'
}
if(accessUpdates)accessUpdates.onmessage=({data})=>{
  if(data!=='rights'&&data!=='logout')return
  if(data==='logout'){
    if(csrf){
      resetVisibleResearch()
      $('workspace').hidden=true
      location.reload()
    }
    return
  }
  if(access){
    access=''
    $('limited').replaceChildren()
    $('limited').hidden=true
    $('welcome').hidden=false
    $('message').textContent='Source rights changed. Check current access before reopening.'
    return
  }
  if(!csrf)return
  hideInaccessibleResearch('Source rights changed in another tab.')
}
function hideInaccessibleResearch(reason){
  const id=run?.id||$('runs').value
  resetVisibleResearch()
  const notice=el('p',reason+' This view and its unsaved drafts were cleared.','warning')
  $('message').replaceChildren(notice)
  if(id){
    const reopen=button('Reopen snapshot',()=>openRun(id))
    $('message').append(reopen)
    reopen.focus()
  }
}
window.addEventListener('pageshow',event=>{
  if(event.persisted){
    resetVisibleResearch()
    $('workspace').hidden=$('limited').hidden=true
    location.reload()
  }
})
async function scoped(path,body,revision,method) {
  const headers={'Authorization':'Bearer '+access}
  if(body) {
    headers['Idempotency-Key']=crypto.randomUUID()
    headers['Content-Type']='application/json'
    headers['If-Match']='"'+revision+'"'
  }
  const response=await fetch('/v1/'+path,{headers,credentials:'omit',cache:'no-store',redirect:'error',
    method:method||(body?'POST':'GET'),body:body?JSON.stringify(body):undefined})
  if([401,403,404].includes(response.status)){
    access=''
    $('limited').replaceChildren()
    $('limited').hidden=true
    $('welcome').hidden=false
    throw Error('Shared view closed. Check current permissions and sign in again.')
  }
  if(response.status===412)throw Error('The review changed. Reload decisions and compare before submitting again.')
  if(!response.ok)throw Error('This token cannot perform the requested action ('+response.status+').')
  return response.json()
}
$('client-login').onsubmit=act(async()=>{
  access=$('token').value.trim()
  $('token').value=''
  try { await openLimited() } catch(e){access='';throw e}
})
async function openLimited(){
  const s=await scoped('session')
  if(!s.audience)throw Error('A scoped token is required.')
  const root=$('limited')
  const leave=button('End access',async()=>{
    try {await scoped('session',null,0,'DELETE')} finally {access='';location.reload()}
  })
  $('welcome').hidden=true
  root.hidden=false
  root.replaceChildren(row(el('small',s.role+' · '+s.audience),button('Reload decisions',openLimited),leave))
  if(s.role==='operator'){
    root.append(el('h2','Capacity'),el('pre',JSON.stringify(await scoped('capacity'),null,2)))
    return
  }
  const reviewer=s.role==='reviewer',judge=s.role==='adjudicator'
  const base='runs/'+s.audience
  const queue=(reviewer||judge)?await scoped(base+'/screening'):{items:[]}
  root.append(el('h1',reviewer?'Independent screening':judge?'Adjudication':'Shared snapshot'))
  if(reviewer)root.append(el('p','Only your own decisions are visible. A new entry preserves each earlier choice.'))
  if(judge&&!queue.items.some(x=>x.state==='disagreement'))root.append(el('p','No unresolved disagreements.'))
  async function batch(cursor){
    const page=await scoped(base+'/hits?limit=25&cursor='+encodeURIComponent(cursor))
    if(!cursor)root.append(el('p',page.status+' · '+page.total+' results · review rule '+page.revision))
    for(const h of page.hits){
      const group=queue.items.filter(x=>x.edition===h.edition)
      if(judge&&!group.some(x=>x.state==='disagreement'))continue
      const card=el('article')
      card.append(el('small',[h.lane,h.language,h.date,h.status].filter(Boolean).join(' · ')),el('h2',h.title))
      const show=el('div')
      card.append(button('Inspect record',async()=>{
        const {edition,warning}=await scoped('editions/'+h.edition)
        show.replaceChildren(el('p',warning),el('p',edition.abstract||'No accessible abstract.'),el('code',edition.sha256||edition.link||edition.id))
        if(s.scopes.includes('passages:read')&&edition.sha256) {
          const section=field('Section heading')
          show.append(section.label,button('Read passage',async()=>{
            const p=await scoped('editions/'+edition.id+'/passages?section='+encodeURIComponent(section.value))
            show.append(el('blockquote',p.quote),el('p','Physical page '+p.locator.page+' · bytes '+p.locator.utf8_bytes.join('–')))
          }))
        }
      }),show)
      if(reviewer||judge) {
        for(const item of group) {
          card.append(el('h3',item.stage+' · '+item.state))
          for(const d of item.decisions)card.append(el('p',[d.action,d.reason,d.note].filter(Boolean).join(' · ')))
        }
        const options=judge?group.filter(x=>x.state==='disagreement').map(x=>x.stage):s.scopes.includes('passages:read')?['title','full text']:['title']
        const stage=field('Stage',options)
        const action=field('Decision',['uncertain','include','exclude','awaiting text'])
        const reason=field('Reason'),note=field('Details','textarea')
        card.append(row(stage.label,action.label),reason.label,note.label,button(judge?'Resolve disagreement':'Save independently',async()=>{
          const current=group.find(x=>x.stage===stage.value)
          const v={run:s.audience,edition:h.edition,stage:stage.value,action:action.value,reason:reason.value,note:note.value,rule:String(page.revision)}
          if(judge)v.resolves=current.decisions.map(d=>d.id)
          else v.prior=current?.decisions[0].id
          await scoped(judge?'adjudications':'decisions',v,queue.revision)
          await openLimited()
        },true))
      }
      root.append(card)
    }
    if(page.next_cursor){
      const more=button('Next records',async()=>{more.remove();await batch(page.next_cursor)})
      root.append(more)
    }
  }
  await batch('')
}

function noticeImport() {
  const file=field('Edition notices CSV')
  file.input.type='file'
  file.input.accept='.csv,text/csv'
  panel('Notice review',el('h2','Import edition notices'),el('p','Use one row per local edition. Include this header and an ISO date. Only import statements you may retain.'),
    el('code','edition,action,date,reporter,link'),file.label,button('Preview notices',async()=>{
      const f=file.input.files[0]
      if(!f||f.size>120*1024)throw Error('Choose a UTF-8 CSV up to 120 KiB.')
      const csv=new TextDecoder('utf-8',{fatal:true}).decode(await f.arrayBuffer())
      const {preview:v}=await request('notice-imports',{csv})
      panel('Notice review',el('h2',v.count+' edition updates'),el('pre',JSON.stringify(v.actions,null,2)),el('pre',csv),
        button('Apply notices',async()=>{
          await request('notice-imports',{csv,confirm:v.digest})
          $('modal').close()
          if(run)await openRun(run.id)
          $('message').textContent=v.count+' notices recorded. Inspect current warnings before reuse.'
        },true))
    }))
}
async function withdraw(m) {
  const {digest}=await request('owner/withdraw',{edition:m.id})
  panel('Rights withdrawal',el('h2',m.title),el('code',m.id),
    el('p','This permanently removes access, search terms, linked review content and unshared source files. Earlier snapshots will show a rights gap. Previously distributed copies and external backups need separate action.'),
    el('p','Close other views first. Connected tabs in this browser clear open records and unsaved review drafts. Other devices and browser profiles may keep displayed copies until closed.','warning'),
    row(button('Cancel',()=>$('modal').close()),button('Withdraw this edition permanently',async()=>{
      await request('owner/withdraw',{edition:m.id,confirm:digest})
      accessUpdates?.postMessage('rights')
      $('modal').close()
      await openRun(run.id)
      $('message').textContent='Rights withdrawn. Record the edition ID for any future restore.'
    })))
}
function notice(m) {
  const action=field('Notice type',['concern','corrected','retracted','reinstated','superseded','changed','deleted','no notice found'])
  const source=field('Reporting source')
  const date=field('Notice date')
  date.input.type='date'
  const link=field('Public notice link · optional')
  panel('Status check',el('h2',m.title),el('code',m.id),action.label,source.label,date.label,link.label,
    button('Record status',async()=>{
      if(!date.value||!source.value)throw Error('Enter the reporter and date.')
      await request('notices',{run:run.id,edition:m.id,action:action.value,reporter:source.value,occurred:date.value,link:link.value})
      await edited(hits.find(h=>h.edition===m.id))
    },true))
}

async function threadPreview(mode,root='',resume=false) {
  const input={run:run.id,mode,root,resume}
  const v=await request('context',{request:input})
  const p=v.plan
  const runButton=button('Confirm simulated reads',async()=>{
    const stop=new AbortController()
    const dialog=$('modal'),ticket=navigation
    const progress=el('p','Paced requests may take up to a minute. Only the pending IDs can resume within the remaining context limit.')
    const cancel=()=>stop.abort()
    const active=()=>dialog.open&&progress.isConnected
    const halt=button('Stop reads',cancel)
    panel('Context',el('h2','Reading the synthetic thread'),progress,halt)
    dialog.addEventListener('close',cancel,{once:true})
    let saved=false
    try {
      const x=await request('context',{request:input,confirm:v.digest},'POST',stop.signal)
      if(!active()||stop.signal.aborted)return
      saved=true
      halt.disabled=true
      progress.textContent='Context saved. Opening results…'
      const q=await request('searches/'+x.question)
      if(!active()||navigation!==ticket)return
      await openQuestion(q,x.run)
      if(active()&&run?.id===x.run)await dismissPanel()
    }catch(e){
      if(!active())return
      if(e.name!=='AbortError'){
        halt.disabled=true
        progress.textContent=saved?'Context saved. Reopen the question from Library.':'Context unavailable. Check the latest saved run before another attempt.'
        throw e
      }
      panel('Context',el('h2','Cancellation requested'),el('p','Reopen the saved question to inspect partial progress. No automatic retry.'))
    }finally{
      dialog.removeEventListener('close',cancel)
    }
  },true)
  runButton.disabled=!p.starts
  panel('Context preview',el('h2',mode==='recent'?'Recent sample only':'Thread '+root),
    el('p',p.message),el('code',p.host+p.path),
    el('p','At most '+p.starts+' starts in the next minute, including a list or root. Already used '+(p.starts_used||0)+' of '+p.structural_limit+'. '+p.spacing_ms+' ms between starts. Five seconds reserved for the last response.'),
    el('p',p.remaining_attempts+' attempts and '+p.remaining_bytes+' decoded bytes left today. Reset '+p.reset+'.'),
    el('p',(p.earliest?'Next opportunity '+p.earliest+' · ':'')+'Stop rule · '+p.stop+' · '+p.bytes_per_attempt+' bytes per attempt.'),
    el('p','Shared installation balance · no external request or payable charge. Only a new confirmation resumes missing context.'),runButton)
}

async function watchPanel() {
  const schedules=await request('subscriptions')
  panel('Simulation calendar',el('h2','Scheduled refresh'),el('p','No background activity. Each step needs a click. The calendar advances through synthetic dates. All reads still count against today’s real ledger. No downloads or notifications.'))
  for (const item of schedules) {
    const control=(title,op)=>button(title,async()=>{
      await request('subscriptions/'+item.id+(op==='revoke'?'':'/'+op),{},op==='revoke'?'DELETE':'POST')
      await watchPanel()
    })
    const local=date=>new Date(date).toLocaleString('en-GB',{timeZone:item.zone})
    const active=item.state==='active'&&Date.parse(item.valid_until)>Date.now()
    const ended=item.state==='expired'||item.state==='revoked'||Date.parse(item.valid_until)<=Date.now()
    const actions=row()
    if(active) {
      actions.append(button('Advance one occurrence',async()=>{
        $('error').textContent='Checking the shared budget and reading simulated sources…'
        const x=await request('subscriptions/'+item.id+'/step',{})
        $('modal').close()
        await openQuestion(await request('searches/'+x.question),x.run)
      },true),control('Pause schedule','pause'))
    }else if(!ended)actions.append(control('Resume schedule','resume'))
    if(!ended)actions.append(control('Revoke schedule','revoke'))
    $('panel').append(el('h3',item.period+' · '+(ended&&item.state!=='revoked'?'expired':item.state)),
      el('p',item.allowed.join(', ')+' · '+item.attempts+' attempts at most'),
      el('p',(ended?'Closed':'Next '+local(item.next))+' · '+item.zone+' · expires '+local(item.expires)),
      el('p',item.detail||'No simulated steps yet'),actions)
  }
  if(run?.mode!=='simulation'||run.schedule){
    $('panel').append(el('p','Open a manual discovery simulation to preview a new schedule.'))
    return
  }
  const zone=field('Time zone',['UTC','Europe/Istanbul','America/Chicago','Europe/London','Asia/Tokyo'])
  const hour=field('Local hour',Array.from({length:24},(_,h)=>String(h)))
  hour.input.value='9'
  const period=field('Repeat',['daily','weekly'])
  const attempts=field('Attempt ceiling'),days=field('Days before expiry')
  for (const [f,n,v] of [[attempts,48,12],[days,30,30]]) {
    f.input.type='number';f.input.min=1;f.input.max=n;f.input.value=v
  }
  $('panel').append(el('h3','New simulation'),row(period.label,zone.label,hour.label),row(attempts.label,days.label),button('Preview schedule',async()=>{
    const spec={run:run.id,period:period.value,zone:zone.value,hour:Number(hour.value),attempts:Number(attempts.value),days:Number(days.value)}
    const view=await request('subscriptions',{request:spec})
    const s=view.plan.proposed
    panel('Schedule preview',el('h2',s.period+' · '+s.zone),
      el('p','Synthetic calendar from '+s.next+' until '+s.expires+'. Grant also expires at '+s.valid_until+'.'),
      el('p','At most '+s.attempts+' attempts per step. Shared automation balance today · '+view.plan.automatic_attempts_left+' attempts and '+view.plan.automatic_bytes_left+' bytes.'),
      el('p','No live requests, file transfers or payable usage. Manual steps only.'),
      ...(view.plan.templates.some(t=>t.interval_ns>=60000000000&&t.query?.language==='tr')?[
        el('p','At a minute or more between starts, only one language fits per host. After a request the other approved language goes first next time. Missed windows stay open.')
      ]:[]),
      ...((s.excluded||[]).map(x=>el('p','Excluded · '+x))),
      detail('Permitted route shapes',...view.plan.templates.map(t=>el('p',t.host+t.path+' '+JSON.stringify(t.parameters)))),
      button('Enable synthetic schedule',async()=>{
        await request('subscriptions',{request:spec,confirm:view.digest})
        await watchPanel()
      },true))
  }))
}
async function alertsPanel(cursor=''){
  if(typeof cursor!=='string')cursor=''
  const {items:list,next_cursor:next}=await request('alerts/stream?limit=25'+(cursor?'&cursor='+encodeURIComponent(cursor):''))
  panel('Updates',el('h2',cursor?'Earlier changes':'Recent changes'),el('p','Acknowledged changes stay in the history. A missing record alone cannot establish withdrawal.'))
  if(cursor)$('panel').append(button('Newest changes',()=>alertsPanel()))
  if(!list.length)$('panel').append(el('p','No recorded changes yet.'))
  const sections=['Warnings','Findings','Coverage']
  for (const group of sections) {
    const subset=list.filter(({change:c})=>{
      if(/coverage|not observed/.test(c.kind))return group==='Coverage'
      if(/retract|concern|correct|revoke|supersed|inspect/i.test(c.kind))return group==='Warnings'
      return group==='Findings'
    })
    if(!subset.length)continue
    $('panel').append(el('h3',group))
    for(const item of subset){
      const c=item.change
      const actions=row(button('Open snapshot',async()=>{
        const saved=await request('runs/'+item.run)
        $('modal').close()
        await openQuestion(await request('searches/'+saved.question),item.run)
        const h=hits.find(x=>x.edition===c.edition)
        if(h)await inspect(h,true)
      }))
      const summary=el('p',[item.at?.slice(0,10),c.family,c.kind,c.to,item.mentions>1?item.mentions+' observations':'',item.acknowledged?'Acknowledged':''].filter(Boolean).join(' · '))
      if(!item.acknowledged){
        const acknowledge=button('Acknowledge',async()=>{
          acknowledge.disabled=true
          try{
            await request('alerts/'+item.id+'/ack',{})
            // Update this row only. A later response must not reopen Updates
            // or replace another dialog after the reader has moved on.
            summary.textContent+=' · Acknowledged'
            acknowledge.remove()
          }finally{acknowledge.disabled=false}
        })
        summary.setAttribute('aria-live','polite')
        actions.append(acknowledge)
      }
      $('panel').append(summary,actions)
    }
  }
  if(next)$('panel').append(button('Earlier changes',()=>alertsPanel(next)))
}
if(!production)$('updates').onclick=act(alertsPanel)
if(!production)$('calendar').onclick=act(watchPanel)

function pickGraph(seeds) {
  const route=field('Citation source',['openalex','opencitations'])
  const depth=field('Hops',['1','2'])
  const list=el('div')
  let choices
  const populate=()=>{
    choices=seeds.filter(x=>route.value!=='openalex'||x.source==='openalex').map(h=>{
      const entry=field(h.source+' · '+h.title)
      entry.input.type='checkbox'
      return {id:h.edition,...entry}
    })
    if(choices[0])choices[0].input.checked=true
    list.replaceChildren(...choices.map(x=>x.label))
    if(!choices.length)list.append(el('p','No eligible seeds for this source.'))
  }
  route.input.onchange=populate
  if(!seeds.some(h=>h.source==='openalex'))route.input.value='opencitations'
  populate()
  panel('Related works',el('h2','Trace citations'),el('p','Select one to three simulated research editions. This adds a separate candidate list. Similarity alone does not establish a citation.'),row(route.label,depth.label),list,
    button('Preview expansion',async()=>{
      const selected=choices.filter(x=>x.input.checked).map(x=>x.id)
      if(!selected.length||selected.length>3)throw Error('Choose one to three seed editions.')
      const spec={run:run.id,seeds:selected,hops:Number(depth.value),provider:route.value}
      const view=await request('expansions',{request:spec})
      const p=view.plan
      panel('Expansion preview',el('h2',p.host),el('p',p.identifiers.join(', ')+' · '+p.operations.join(', ')),
        el('p',p.hops+' hop(s) · at most '+p.max_attempts+' requests in 60 seconds · 50 new families · 100 edges'),
        el('p','Each hop may use returned identifiers on this same fixture route. Counts against the shared budget. No external calls.'))
      if(!p.max_attempts){$('panel').append(el('p','Check provider limits and available capacity.'));return}
      $('panel').append(button('Confirm simulated expansion',async()=>{
        $('error').textContent='Reading simulated neighbors…'
        const x=await request('expansions',{request:spec,confirm:view.digest})
        $('modal').close()
        await openQuestion(question,x.run)
      },true))
    },true))
}
function drawGraph(g) {
  const pool=el('div')
  pool.append(el('p','Seed · '+g.seed_identifiers.join(', ')+' · '+g.hops+' hop(s) · '+g.attempts+' requests via '+g.provider))
  for(const m of g.pool||[])pool.append(el('h3',[m.id,m.title].filter(Boolean).join(' · ')),el('p',[m.date,m.reason,m.matching_terms+' matching terms'].filter(Boolean).join(' · ')))
  for(const path of g.edges||[])pool.append(el('p',path.source+' '+path.relation+' '+path.target+' · '+path.via))
  if(g.frontier?.length)pool.append(el('p','Unresolved · '+g.frontier.join(', ')))
  pool.append(el('p','Suggestions are separate from ranked hits. Similarity is not a citation.'))
  return detail('Related works · '+(g.pool||[]).length+' candidates · '+(g.edges||[]).length+' paths',pool)
}

function recordLink(h,target='') {
  const others=hits.filter(x=>x.edition!==h.edition)
  const to=field('Second edition',[])
  for(const x of others)to.input.add(new Option(x.title+' · '+x.source+' · '+x.edition.slice(-6),x.edition))
  if(target)to.input.value=target
  const type=field('Relationship',['possible_same_work','same_work','same_study','preprint_of','supersedes','prefer','split','independent_replication','supplements','reports_on','replies_to','corrects','retracts','reinstates'])
  const why=field('Reason and reviewed conditions','textarea')
  panel('Study links',el('h2',h.title),type.label,to.label,why.label,
    el('p','Describe how this edition relates to the second. Check authors, cohort, methods, versions and source hashes. A study link groups reports without moving the original passages.'),
    el('p','Prefer marks this edition for reading. Split separates this edition from all previous groupings. Independent replication requires a separate research judgment.'),
    button('Record relationship',async()=>{
      if(!why.value.trim())throw Error('Explain this link or split.')
      await request('relations',{run:run.id,edition:h.edition,target:to.value,action:type.value,reason:why.value})
      setReviewState(await request('runs/'+run.id+'/review-state'))
      await findings()
    },true))
}
function inspectLink(id,label,evidenceID,target) {
  const h=hits.find(x=>x.edition===id)
  if(!h)return el('p','Edition unavailable')
  const ticket=navigation
  return button(label||h.title,async()=>{
    await dismissPanel()
    if(ticket!==navigation||$('modal').open)return
    filterLane('all')
    await inspect(h,true,evidenceID,target)
    $('reader').focus()
  })
}
async function showBrief(revision,expected) {
  const id=run.id,ticket=navigation
  const waiting=el('p','Checking the current revision, rights and passage bytes…')
  panel('Cited summary',waiting)
  const back=button('Back to findings',findings)
  let v
  try {
    v=await request('owner/brief/'+id+'?revision='+revision,undefined,'GET',undefined,expected)
  }catch(e){
    if(!waiting.isConnected)return
    waiting.replaceWith(el('p','Summary withheld. Reopen Findings to review the current evidence.','warning'),back)
    throw e
  }
  if(ticket!==navigation||!waiting.isConnected)return
  const host=$('panel')
  panel('Cited summary',el('h2',v.outcome),el('p','Coverage · '+v.coverage+'  /  Revision '+v.revision+'  /  Run '+id),
    el('p','Your saved statements and exact quotations. Review the scope, methods and contrary reports before relying on a claim. A byte match alone cannot establish support.'))
  if(v.pending?.length)host.append(el('p',quantity(v.pending.length,'claim')+' outside the summary. Check these for contrary reports.','warning'))
  if(v.stop)host.append(el('p','All statements withheld · '+v.stop,'warning'))
  for(const line of v.statements||[]){
    const article=el('section',undefined,'finding')
    article.append(el('small',line.claim_id+' · '+line.form+' · '+line.stance),el('h3',line.text))
    if(line.conditions)article.append(el('p','Conditions · '+line.conditions))
    if(line.rationale)article.append(el('p','Rationale · '+line.rationale))
    if(line.methods)article.append(el('p','Method note · '+line.methods))
    for(const ref of line.citations){
      const l=ref.locator,words=el('blockquote')
      words.append(el('mark',ref.quote))
      const loc=(l.section||'Text')+' ¶'+l.paragraph+' · page '+l.page+' · bytes ['+l.utf8_bytes.join(', ')+')'
      const digests=detail('Verify hashes',el('p','Edition text'),el('code',ref.sha256),el('p','Quotation'),el('code',ref.quote_sha256))
      if(ref.original_sha256)digests.append(el('p','Original file'),el('code',ref.original_sha256))
      article.append(el('p','Scope · '+ref.scope),words,el('p',loc),
        el('p',[ref.lane,ref.source,'edition '+ref.version,ref.warning].join(' · ')),digests,
        inspectLink(ref.edition,'Inspect '+ref.evidence_id+' in '+ref.edition,ref.evidence_id))
    }
    host.append(article)
  }
  if(v.pending?.length){
    host.append(el('h3','Review separately in Findings'))
    for(const c of v.pending){
      const label=[c.claim_id,c.stance].join(' · ')
      host.append(c.edition?row(inspectLink(c.edition,label,undefined,{noCitation:true})):el('p',label))
    }
  }
  host.append(detail('Summary fingerprint',el('code',v.digest)),
    row(back,button('Recheck summary',()=>showBrief(revision,v.digest))))
  if(expected)host.append(el('p','Fingerprint and passages verified again.'))
  $('modal').scrollTop=0
  back.focus({preventScroll:true})
}
async function findings(destination){
  const token=navigation
  const report=await request('runs/'+run.id+'/findings')
  if(token!==navigation)return
  // Withdrawal and expiry can change access without changing the event
  // sequence. Compare the visible edition set before reusing any UI state.
  const visible=new Set((report.families||[]).flatMap(g=>g.editions||[]))
  const current=()=>visible.size===hits.length&&hits.every(h=>visible.has(h.edition))&&
    events.revision===report.revision&&JSON.stringify(events.issues)===JSON.stringify(report.issues||[])
  if(!current()){
    const id=run.id
    await openRun(id)
    if(navigation!==token+1||run?.id!==id)return
    if(!current())throw Error('Access or review changed. Reopen Findings.')
  }
  if(destination==='attention')return showAttention(report)
  const replication=report.reviewed_replication_pairs?
    quantity(report.reviewed_replication_pairs,'reviewed replication pair')+' across '+quantity(report.units_in_reviewed_pairs,'unit'):'0 reviewed replication pairs'
  panel('Findings',el('h2','What does the evidence say?'),
    el('p',quantity(report.linked_study_units,'linked study unit')+' · '+replication+' · '+quantity(report.unassigned_research_editions,'research edition')+' with no assigned study'),
    el('p','Discussion, secondary coverage and datasets do not add trial confirmations. Open a finding to check its source.'),
    row(button('Study families',()=>showFamilies(report)),button('Timeline',()=>showTimeline(report)),button('Attention',()=>showAttention(report))))
  if(events.issues.length)$('panel').append(el('p',quantity(events.withheld,'linked claim')+' withheld pending citation checks.','warning'),button('Inspect citation issues',showCitationIssues))
  else if(briefs)$('panel').append(button('Review cited summary',()=>showBrief(report.revision)))
  if(!events.withheld&&!report.cards?.length)$('panel').append(el('p','No saved findings yet. Select a result and choose Add interpretation.'))
  $('panel').append(button('Add unlinked finding',()=>editFinding(undefined,undefined,undefined,true)))
  if(report.cards?.length){
    const counts=new Map()
    for(const f of report.cards){
      const key=f.binding_issue?'needs review':f.claim.stance
      counts.set(key,(counts.get(key)||0)+1)
    }
    $('panel').append(el('p','Recorded stances · '+[...counts].map(([k,n])=>k+' '+n).join(' / ')))
  }
  for(const f of report.cards||[])$('panel').append(findingCard(f,report))
}
function showFamilies(report){
  panel('Study families',el('h2','Reports and shared data'),button('Back to findings',findings))
  for(const g of report.families||[]){
    const nodes=[]
    for(const id of g.editions){
      const h=hits.find(x=>x.edition===id)
      nodes.push(row(inspectLink(id,(g.preferred===id?'Preferred · ':'')+h.title),button('Review links',()=>recordLink(h))))
    }
    $('panel').append(el('hr'),el('small',g.lane+' · '+(g.studies?.length||0)+' linked units'),...nodes)
  }
  const name=id=>hits.find(h=>h.edition===id)?.title||'Unavailable edition'
  if(report.suggestions?.length)$('panel').append(el('h3','Possible links · unmerged'))
  for(const pair of report.suggestions||[]){
    $('panel').append(button(name(pair.edition)+' / '+name(pair.target),()=>recordLink(hits.find(x=>x.edition===pair.edition),pair.target)),el('p',pair.reason))
  }
  if(report.more)$('panel').append(el('p',report.more+' more possible links. Narrow your search to inspect.'))
  for(const l of report.links||[])$('panel').append(detail(name(l.edition)+' · '+l.action+' · '+name(l.target),el('p',l.reason+' · '+l.reviewer+' · '+l.at)))
}
function showTimeline(report) {
  const basis=field('Date basis',['publication','event','indexed','registered','uploaded','observed','changed'])
  const result=el('section')
  const render=()=>{
    const order=report.timeline?.slice()||[],key=basis.value
    const precise=order.filter(row=>row[key]?.length>=10)
    precise.sort((a,b)=>b[key].localeCompare(a[key]))
    result.replaceChildren(el('h3','Recorded dates'))
    const add=r=>result.append(el('p',(r[key]||'Unknown')+(key==='event'&&r.event_through?' through '+r.event_through:'')),inspectLink(r.edition))
    precise.forEach(add)
    result.append(el('h3','Uncertain or unavailable dates'))
    order.filter(row=>!row[key]||row[key].length<10).forEach(add)
  }
  basis.input.onchange=render
  panel('Timeline',el('h2','When did it happen?'),button('Back to findings',findings),basis.label,
    el('p','Indexed means first appearance in the reporting index. Registered means DOI registration. Uploaded means the dataset deposit date. Observed means the first local capture. Changed uses available updates and notices. A date without a time stays a date.'),result)
  render()
}
function showAttention(report){
  const a=report.attention, ticket=navigation, current=run.id
  const comparison=!a.reason&&a.previous_snapshots>0
  const note=comparison?
    a.previous_eligible+' previous and '+a.current_eligible+' current eligible origins · '+quantity(a.current_snapshots,'snapshot')+' per window':
    quantity(a.current_eligible,'eligible origin')+' in '+quantity(a.current_snapshots,'snapshot')+' · no comparable baseline'
  panel('Attention',el('h2','Threads and news origins'),button('Back to findings',findings),
    el('p',a.from+' to '+a.through+' · '+a.version),el('p',note),
    el('p',a.reason||'Increasing requires at least three origins and twice the previous count. Three or more with a zero baseline are first observed.',a.reason?'warning':''),
    detail('What counts as attention?',
      el('p','Seven-day windows. Count each discussion root or news publisher once per phrase. Two or more origins suggest recurrence. A pair of words from titles is a suggestion for review.'),
      el('p','Missing or coarse dates · '+a.undated+'. Dates partly outside the window · '+a.boundary_dates+'. Both groups are excluded.'),
      el('p','Attention measures mentions. A thread adds no trial, even if many replies agree. Examples open a saved snapshot and never follow an external link.')))
  const contributor=(v,period,j)=>button(period+' '+(j+1)+' · '+v.lane+' · '+v.source+' · '+v.date,async()=>{
    await dismissPanel()
    if(ticket!==navigation||$('modal').open)return
    if(v.run!==current&&![...$('runs').options].some(o=>o.value===v.run)){
      $('runs').add(new Option('Earlier snapshot · '+v.run.slice(-6),v.run))
    }
    await openRun(v.run,{edition:v.edition,hash:v.sha256,noCitation:true,topic:true})
    if(ticket+1===navigation&&run?.id===v.run){
      const here=navigation
      $('coverage').append(button('Back to attention',async()=>{
        if(here!==navigation)return
        await openRun(current)
        if(here+1!==navigation||run?.id!==current)return
        if(!$('modal').open)await findings('attention')
      }))
    }
  })
  if(!a.phrases?.length)$('panel').append(el('p','No mapped or recurring phrases found.'))
  for(const v of a.phrases||[]){
    const count=(comparison?v.previous+' → ':'')+v.current+' · '+v.state
    const examples=[...(v.current_examples||[]).map((d,i)=>contributor(d,'Current',i)),
      ...(v.previous_examples||[]).map((d,i)=>contributor(d,'Previous',i))]
    $('panel').append(el('h3',v.phrase+(v.candidate?' · suggested phrase':'')),el('p',count))
    if(examples.length)$('panel').append(detail('Inspect origins for '+v.phrase,
      el('p','One example per origin, up to six per window.'),...examples))
  }
  if(a.more_phrases)$('panel').append(el('p',a.more_phrases+' additional phrases omitted. Review a narrower question.'))
}
$('findings').onclick=act(findings)

$('list').addEventListener('keydown',event=>{
  if(!['ArrowDown','ArrowUp','Home','End'].includes(event.key)||event.altKey||event.metaKey||event.ctrlKey)return
  const list=[...$('list').querySelectorAll('button')]
  const index=list.indexOf(event.target)
  if(index<0)return
  event.preventDefault()
  const next=event.key==='Home'?0:event.key==='End'?list.length-1:index+(event.key==='ArrowDown'?1:-1)
  list[Math.min(Math.max(0,next),list.length-1)].focus()
})

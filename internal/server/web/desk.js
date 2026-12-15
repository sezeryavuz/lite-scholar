// SPDX-License-Identifier: Apache-2.0
'use strict'

let profile, deskVersion=0, ordered=[], recentPage='home'
const providerName=id=>({csl:'CSL',bibtex:'BibTeX',ris:'RIS',arxiv:'arXiv',crossref:'Crossref',crossref_polite:'Crossref (contact)',datacite:'DataCite',
  pubmed:'PubMed',openalex:'OpenAlex',openaire:'OpenAIRE',pmc_id:'PMC identifiers',pmc:'PMC',pmc_cloud:'PMC archive',
  github:'GitHub',stack:'Stack Overflow',hn_search:'Hacker News',hn_official:'Hacker News items',doaj:'DOAJ',
  trdizin:'TR Dizin',nasa:'NASA',w3c:'W3C',mit:'MIT',trt:'TRT',opencitations:'OpenCitations',local:'Library'}[id]||id)
const errorMessage=code=>({
  check_terms_identifier_and_limits:'Check the search terms and limits. Use a DOI, arXiv, PubMed, PMC or OpenAlex link for an identifier lookup.',
  metadata_only:'This installation supports text and CSL-JSON only. Open a full installation for other formats.',
  invalid_input:'Check the file format, metadata and allowed values. Nothing was accepted for this request.',
  rights_denied:'Check permissions, file type and reader availability before trying again.',
  preview_changed_or_expired:'Your permissions, limits or selection changed. Review this search again.',
  unsupported_provider_input:'Check the input format and whether this source is enabled.',
  accounting_or_policy_unavailable:'Source permission or usage history could not be verified. Search the library only.',
  discovery_busy:'A search is already running. Check Activity before starting another.',
  capacity:'There is not enough working space. Review storage under Settings.'
}[code])

function check(text,checked=false){
  const x=field(text)
  x.input.type='checkbox'
  x.input.checked=checked
  x.label.className='tick'
  x.label.prepend(x.input)
  return x
}
function resetDesk(){
  deskVersion++
  ordered=[]
  if($('desk'))eraseInputs($('desk'))
}
function switchPage(name){
  resetDesk()
  recentPage=name
  for(const b of document.querySelectorAll('nav button')){
    if(b.id===name)b.setAttribute('aria-current','page')
    else b.removeAttribute('aria-current')
  }
  $('message').textContent=''
  $('desk').hidden=false
  $('study').hidden=true
  const root=el('div')
  $('desk').replaceChildren(root)
  window.scrollTo(0,0)
  return root
}
function enterStudy(){
  resetDesk()
  $('desk').replaceChildren()
  $('desk').hidden=true
  $('study').hidden=false
  $('more-tools').setAttribute('aria-expanded','false')
  $('back').textContent=recentPage==='library'?'Back to library':recentPage==='activity'?'Back to activity':'Back to search'
  window.scrollTo(0,0)
}
function openStudy(q,id){
  return openQuestion(q,id)
}
async function openSaved(data){
  await dismissPanel()
  await openStudy(await request('searches/'+data.question),data.run)
}

function historyRows(questions){
  const list=el('div',undefined,'history')
  for(const q of questions){
    const b=button('',()=>openStudy(q))
    const kind=q.protocol?.selection==='collection'?'Collection':q.protocol?.research?'Search':'Saved question'
    b.append(el('span',q.original),el('span',kind,'type'),el('time',q.created.slice(0,10)+' · '+q.created.slice(11,16)+' UTC'))
    list.append(b)
  }
  return list
}

async function home(){
  const root=switchPage('home')
  root.className='landing'
  const [cap,questions]=await Promise.all([request('capabilities'),request('searches')])
  if(!root.isConnected)return
  profile=cap
  const enabled=cap.sources.filter(v=>v.configured)
  const form=el('form')
  form.autocomplete='off'
  const query=el('input')
  query.id='topic';query.type='search';query.required=true
  query.spellcheck=false;query.maxLength=512
  query.placeholder='Topic, question or publication identifier'
  query.setAttribute('aria-label','Research question')
  const go=el('button','Search','primary')
  const bar=row(query,go)
  bar.className='research-bar'
  const local=check('Search only my library')
  const sources=enabled.map(s=>[s.id,check(providerName(s.id))])
  const domain=field('Scope',['All sources','Academic and data','Context and news'])
  const kind=field('Type',['Any type','article','article-journal','preprint','dataset','software','news','story','document'])
  const from=field('Published from'),to=field('Published through'),lang=field('Language code')
  from.input.placeholder='YYYY';to.input.placeholder='YYYY';lang.input.placeholder='Any'
  const pages=field('Pages per source',['1','2','3','4'])
  const limit=field('Result limit',['100','10','25','50','200','600'])
  const starts=field('Request limit',['48','1','3','6','12','24'])
  const bytes=field('Transfer limit (MiB)',['12','1','3','6'])
  const seconds=field('Time limit (seconds)',['60','15','30'])
  const citations=check('Include references and citing works for a DOI')
  const balance=field('Public DOI for OpenAlex balance check')
  const filters=el('div',undefined,'fields')
  for(const f of [domain,kind,from,to,lang,limit])filters.append(f.label)
  const advanced=detail('Search options',filters)
  if(enabled.length){
    const budget=el('div',undefined,'fields')
    for(const f of [pages,starts,bytes,seconds])budget.append(f.label)
    advanced.append(local.label,el('p','Leave sources unchecked for automatic selection.'),row(...sources.map(([,x])=>x.label)),budget)
    if(enabled.some(x=>x.id==='opencitations'))advanced.append(citations.label)
    if(enabled.some(x=>x.id==='openalex'))advanced.append(balance.label)
  }
  const summary=el('p',cap.network?'Library and enabled sources · Review before sending':'Local only · Nothing leaves this library','scope')
  form.append(bar,row(advanced,summary))
  form.onsubmit=act(async()=>{
    const data={query:query.value.trim(),limit:+limit.value}
    if(!data.query)throw Error('Enter a question or identifier.')
    if(local.input.checked)data.local=true
    if(!data.local&&enabled.length){
      const ids=sources.filter(([,x])=>x.input.checked).map(([id])=>id)
      if(ids.length)data.sources=ids
      if(balance.value)data.balance_doi=balance.value.trim()
      if(citations.input.checked)data.citations=true
      Object.assign(data,{pages:+pages.value,requests:+starts.value,bytes:+bytes.value*1048576,seconds:+seconds.value})
    }
    if(domain.input.selectedIndex)data.domain=domain.input.selectedIndex===1?'academic':'developments'
    if(kind.input.selectedIndex)data.kind=kind.value
    for(const [k,f] of Object.entries({from,to,language:lang}))if(f.value.trim())data[k]=f.value.trim()
    go.disabled=true;go.textContent='Searching…'
    try{await investigate(data)}finally{go.disabled=false;go.textContent='Search'}
  })
  root.append(el('h1','Find publications'),form)
  if(questions.length){
    root.append(row(el('h2','Recent activity'),button('View all',activity)),historyRows(questions.slice(0,5)))
  }else{
    const help=el('section',undefined,'first')
    help.append(el('h2','Start your library'),el('p',cap.network?'Search enabled sources or bring your own publications.':'Add a publication to search it here. To search external sources, check your connections.'),
      row(button('Add publications',()=>shelf()),button('Source settings',preferences)))
    root.append(help)
  }
  query.focus()
}

async function investigate(data){
  const ticket=deskVersion
  const result=await request('research',data)
  if(ticket!==deskVersion)return
  if(result.state==='review'){
    const approve=button('Approve and search',async()=>{
      approve.disabled=true
      try{await investigate({...data,confirm:result.confirm})}finally{approve.disabled=false}
    },true)
    panel('Public search',el('h2','Share these public terms?'),el('p',result.terms,'terms'),
      el('p',result.providers.map(providerName).join(' · ')),
      el('p','Sources receive your network address and may log requests. Permit personal storage of returned metadata here.'),
      ...result.inputs.map(id=>el('p',providerName(id)+' will use your session input.','warning')),
      ...(result.gaps||[]).map(g=>el('p',providerName(g.source)+' · '+g.reason,'warning')),
      el('p','Up to '+result.requests+' requests · '+Math.ceil(result.bytes/1048576)+' MiB · '+result.seconds+' s · no paid usage'),
      detail('What each source receives',...result.routes.map(r=>el('p',[providerName(r.provider),r.terms||r.id||'No query terms',r.from,r.to].filter(Boolean).join(' · ')))),
      row(approve,button('Search library only',()=>investigate({query:data.query,local:true,kind:data.kind,language:data.language,from:data.from,to:data.to,domain:data.domain,limit:data.limit}))))
    return
  }
  if(result.job)return watchJob(result.job,{question:result.question})
  await openSaved(result)
}

function statusText(c){
  if(c.http===429)return 'Rate limit reached'
  if([401,403].includes(c.http)||c.status==='authentication_required')return 'Authorization required'
  if(c.status==='invalid')return 'Response rejected'
  return ({ok:'Checked',empty:'No matches',partial:'Incomplete',unsupported:'Unsupported',unavailable:'Unavailable',denied:'Permission denied',truncated:'Limit reached'}[c.status]||c.status)
}
function showCoverage(){
  ordered=[...hits]
  const x=$('coverage')
  const local=run.mode==='local'
  const label=run.coverage_complete?(local?'Library only':run.mode==='collection'?'Selected records':'Selected sources checked'):'Partial coverage'
  const summary=detail(label+' · '+quantity(hits.length,'record'),
    ...run.sources.map(c=>el('p',[providerName(c.source),statusText(c),c.observed?quantity(c.observed,'record'):'',c.reason,c.translation_loss,c.omitted?c.omitted+' omitted':'',c.preserved?'previously saved':''].filter(Boolean).join(' · '))),
    el('p','Coverage applies to this selection only. Publications and versions may describe the same study.'))
  if(run.mode==='connected')titleScreen(run,summary)
  if(run.mode==='attachment')attachmentCoverage(run,summary)
  const details=run.sources.filter(c=>c.request||c.provider_translation||c.page||c.frontier?.length||c.attempts)
  if(details.length)summary.append(detail('Requests and gaps',...details.map(c=>el('p',[providerName(c.source),c.operation,c.finished,c.attempts?quantity(c.attempts,'attempt'):'',c.page?'page '+c.page:'',c.total!=null?'reported total '+c.total:'',c.frontier?.length?c.frontier.length+' pending':'',c.provider_translation,c.request].filter(Boolean).join(' · ')))))
  summary.className=run.coverage_complete?'complete':'partial'
  x.replaceChildren(summary)
  const actions=row()
  $('refresh').hidden=!!question.protocol?.research||run.mode!=='local'
  if(question.protocol?.research?.startsWith('{')&&['local','connected'].includes(run.mode)){
    let r
    try{r=JSON.parse(question.protocol.research)}catch{r=null}
    if(typeof r?.query==='string'&&r.query===question.original){
      delete r.confirm;delete r.resume
      const base=run.id
      actions.append(button('Refresh search',()=>investigate({...r,base})))
      if(!run.coverage_complete&&!local)actions.append(button('Resume gaps',()=>investigate({...r,base,resume:true})))
    }
  }
  if(run.observations?.length)actions.append(button('Source rankings',showOriginalLists))
  if(run.discovery_plan?.routes?.length===1&&run.discovery_plan.pages===1&&['datacite','hn_search','nasa','mit','w3c','trt','arxiv','openaire','trdizin','github','stack','doaj'].includes(run.discovery_plan.routes[0].provider)){
    const plan={mode:'connected',question:question.id,pages:1,routes:run.discovery_plan.routes}
    actions.append(button('Monitor',()=>panel('Monitor this search',scheduleForm(plan))))
  }
  if(hits.length>0){
    if(hits.length>100)summary.append(el('p','Save collection includes the first 100 visible results. Use Library to choose individual records.'))
    const order=field('Sort results',['Relevance','Newest first','Title'])
    order.input.id='order'
    order.input.onchange=()=>filterLane($('lanes').querySelector('[aria-pressed=true]')?.dataset.lane||'all')
    actions.append(order.label,button('Save collection',()=>assemble(hits.slice(0,100).map(h=>h.edition),run.mode==='collection'?run.id:'')))
  }
  x.append(actions)
}
function resultOrder(){
  hits=[...ordered]
  if($('order')?.selectedIndex===1)hits.sort((a,b)=>(b.date||'').localeCompare(a.date||''))
  if($('order')?.selectedIndex===2)hits.sort((a,b)=>a.title.localeCompare(b.title))
}

async function activity(){
  const root=switchPage('activity')
  const [questions,jobs]=await Promise.all([request('searches'),request('activity')])
  if(!root.isConnected)return
  root.append(row(el('h1','Activity'),button('Updates',()=>alertsPanel()),button('Scheduled searches',savedWatches)))
  for(const j of jobs.filter(j=>j.state==='running')){
    root.append(row(el('p','Searching · '+(j.pages_processed||0)+' pages'),button('Cancel search',async()=>{await request('jobs/'+j.job+'/cancel',{});await activity()})))
  }
  const history=detail('Recent jobs',...jobs.map(j=>el('p',j.state+' · '+j.job.slice(-6))))
  if(jobs.length)root.append(history)
  if(questions.length)root.append(el('h2','Searches and collections'),historyRows(questions))
  else root.append(el('p','No saved searches. Start from Search.'))
}

async function assemble(editions,base=''){
  if(!editions.length)throw Error('Select at least one record.')
  const name=field('Collection name')
  panel('Save collection',el('h2',quantity(editions.length,'selected edition')),name.label,
    button('Save selection',async()=>{
      const data=await request('collections',{name:name.value,editions,base})
      await openSaved(data)
    },true))
  name.input.focus()
}

async function inspectSaved(id){
  const item=await request('editions/'+id)
  const link=row(button(readingLabel(item.edition),()=>openDocument(id),true),button('Start a review',async()=>{
    const saved=await request('searches',{original:item.edition.title,query:id,mode:'identifier'})
    const response=await request('searches/'+saved.question+'/runs',{mode:'local'})
    await openSaved({...saved,...response})
  }))
  panel('Publication details',el('h2',item.edition.title),el('p',[item.edition.source,item.edition.date,item.warning].filter(Boolean).join(' · ')),link)
  $('panel').append(el('p','Starting a review saves this edition as a new search in Activity.'))
  publicationActions($('panel'),item)
  if(item.edition.abstract)$('panel').append(detail('Abstract',el('p',item.edition.abstract)))
}

function publicationActions(out,result){
  const m=result.edition
  if(result.authors)out.append(el('p',result.authors.join(' · ')))
  if(m.conflicts?.length)out.append(el('p','Review conflicting fields · '+m.conflicts.join(', '),'warning'))
  if(m.origins?.title==='first line candidate'||m.origins?.title==='placeholder')out.append(el('p','Title unverified. Check the original document.','warning'))
  const facts=detail('Metadata and versions',el('p','Current status · '+result.warning))
  if(result.subjects?.length)facts.append(el('p','Subjects · '+result.subjects.join(' · ')))
  for(const [name,value] of Object.entries({...result.bibliography,DOI:m.doi,language:m.language,version:m.version,source:m.source,date:m.date,link:m.link,'edition ID':m.id})){
    if(value)facts.append(el('p',name+' · '+value))
  }
  for(const [field,origin] of Object.entries(m.origins||{}))facts.append(el('p',field+' — '+origin))
  if(m.source==='local'&&!m.attached_to&&m.rights?.index)facts.append(button('Edit metadata',()=>editMetadata(m)))
  facts.append(button('Compare related editions',()=>compareEditions(m)))
  out.append(facts)
}

async function compareEditions(m,cursor=''){
  const page=await request('editions/'+m.id+'/related?limit=20'+(cursor?'&cursor='+encodeURIComponent(cursor):''))
  panel('Possible relationships',el('h2',m.title),el('p',page.items.length?'Review each link before grouping studies.':'No matching title, file, DOI or family in this library.'))
  for(const v of page.items)$('panel').append(el('p',[v.relation,v.date,v.source,v.version].filter(Boolean).join(' · ')),button(v.title,()=>inspectSaved(v.edition)))
  if(page.next_cursor)$('panel').append(button('More editions',()=>compareEditions(m,page.next_cursor)))
}

function editMetadata(m){
  const fields=['title','authors','date','language','version','journal','doi'].map(k=>[k,field(k==='authors'?'Authors separated by semicolons':k[0].toUpperCase()+k.slice(1))])
  panel('Correct metadata',el('h2',m.title),el('p','Fill only the fields to change. A new edition retains the same file and permissions. Evidence stays on the original.'),
    ...fields.map(([,v])=>v.label),button('Save as new edition',async()=>{
      const data=Object.fromEntries(fields.filter(([,v])=>v.value.trim()).map(([k,v])=>[k,v.value.trim()]))
      const r=await request('editions/'+m.id+'/metadata',data)
      await inspectSaved(r.edition)
    },true))
}
async function shelf(){
  const root=switchPage('library')
  root.append(el('h1','Library'))
  const files=el('input');files.type='file';files.multiple=true;files.id='uploads'
  files.accept=profile.metadata_only?'.txt,.json':'.txt,.md,.json,.bib,.ris,.pdf'
  files.setAttribute('aria-label','Choose files')
  const box=el('section',undefined,'drop')
  const kinds=profile.metadata_only?'Text and CSL-JSON only':'PDF, text, CSL-JSON, BibTeX or RIS'
  box.append(el('h2','Drop files here'),el('p',kinds),files)
  files.onchange=act(()=>{if(files.files.length)intake(Array.from(files.files));files.value=''})
  box.ondragover=e=>{e.preventDefault();box.classList.add('over')}
  box.ondragleave=()=>box.classList.remove('over')
  box.ondrop=act(e=>{box.classList.remove('over');intake(Array.from(e.dataTransfer.files))})
  const lookup=el('form')
  const identifier=field('DOI or publication URL')
  identifier.input.placeholder='https://doi.org/…';identifier.input.autocomplete='off'
  identifier.input.required=true
  lookup.append(identifier.label,el('p',profile.network?'Resolve metadata only. Files stay private.':'Connections off. Only saved identifiers can match.'),
    el('button','Find publication','primary'))
  lookup.onsubmit=act(()=>{
    const query=identifier.value.trim()
    if(!/^(?:(?:doi:\s*)?10\.\d{4,9}\/|https:\/\/|(?:arxiv|pmid):|PMC\d|\d{4}\.\d{4,5})/i.test(query))throw Error('Enter a DOI or a supported publication link. Use Search for topics.')
    return investigate({query})
  })
  root.append(row(box,lookup))
  if(announcements)root.append(button('Add an announcement',announcementForm))
  const search=el('form')
  search.className='row'
  const text=field('Filter publications')
  text.input.placeholder='Title, source or DOI'
  const lane=field('Show',['All','research','data','news','discussion','relationships'])
  const list=el('div',undefined,'shelf')
  const selected=new Set()
  const collect=button('Save selection',()=>assemble([...selected]))
  collect.disabled=true
  search.append(text.label,lane.label,el('button','Filter'),collect)
  root.append(search,list)
  const refresh=async(cursor='')=>{
    const q=new URLSearchParams({text:text.value,lane:lane.input.selectedIndex?lane.value:'',limit:25})
    if(cursor)q.set('cursor',cursor)
    const page=await request('library?'+q)
    if(!root.isConnected)return
    if(!cursor)list.replaceChildren()
    if(!page.items.length)list.append(el('p',text.value?'No matching publications.':'No publications in this view.'))
    for(const entry of page.items){
      const c=check('Select '+entry.title,selected.has(entry.edition))
      c.input.onchange=()=>{
        if(c.input.checked&&selected.size===100){c.input.checked=false;showError(Error('Select up to 100 editions.'));return}
        if(c.input.checked)selected.add(entry.edition);else selected.delete(entry.edition)
        collect.disabled=!selected.size;collect.textContent='Save selection'+(selected.size?' ('+selected.size+')':'')
      }
      const open=button('',()=>inspectSaved(entry.edition))
      open.append(el('strong',entry.title),el('span',[providerName(entry.source),entry.kind==='article-journal'?'Journal article':entry.kind,entry.date,entry.doi,entry.document?'File saved':'Metadata',entry.warning==='unchecked'?'':entry.warning].filter(Boolean).join(' · ')))
      const read=button(entry.document?'Read':'Record',()=>openDocument(entry.edition))
      read.setAttribute('aria-label',read.textContent+' · '+entry.title)
      list.append(row(c.input,open,read))
    }
    if(page.next_cursor){
      const more=button('More publications',async()=>{more.remove();await refresh(page.next_cursor)})
      list.append(more)
    }
  }
  search.onsubmit=act(()=>refresh())
  await refresh()
  const questions=await request('searches')
  const collections=questions.filter(q=>q.protocol?.selection==='collection')
  if(collections.length)root.append(el('h2','Collections'),historyRows(collections))
}

function intake(files){
  if(!files.length||files.length>20)throw Error('Select between one and twenty files.')
  const allow=check('I can store, display and index these files on this installation.')
  const host=check('I also have permission for hosted storage.')
  const quote=check('Allow quotation')
  const lab=check('Allow sharing with authorized readers')
  const until=field('Permission expires (optional)');until.input.type='date'
  const basis=field('Permission basis');basis.input.placeholder='Personal copy, author permission or license'
  const extra=detail('Permissions and optional metadata',basis.label,until.label,quote.label,lab.label)
  const title=field('Document title'),language=field('Language'),version=field('Version')
  if(files.length===1)extra.append(title.label,language.label,version.label)
  const consent=button('Import',async()=>{
    if(!allow.input.checked||profile.metadata_only&&!host.input.checked)throw Error('Check storage permission first.')
    consent.disabled=true
    const rights={basis:basis.value.trim()||'Permission confirmed by owner',retain:true,index:true,display:true,quote:quote.input.checked,lab:lab.input.checked,host:host.input.checked}
    if(until.value)rights.until=new Date(until.value).toISOString()
    const log=el('div')
    panel('Adding files',log)
    let count=0
    const seen=new Set()
    for(const [i,file] of files.entries()){
      if(!log.isConnected||!$('modal').open)return
      const progress=el('p','Reading '+(i+1)+' of '+files.length+'…')
      log.append(progress)
      try{
        const data=new FormData()
        data.append('metadata',JSON.stringify({format:'auto',title:title.value,language:language.value,version:version.value,rights}))
        data.append('file',file,'document')
        const result=await request('imports',data)
        count+=result.count
        progress.textContent=seen.has(result.edition)?'Duplicate · same edition retained':quantity(result.count,'record')+' accepted'
        seen.add(result.edition)
        log.append(button('Inspect record '+(i+1),()=>inspectSaved(result.edition)))
      }catch(error){progress.textContent='File '+(i+1)+' · '+error.message;progress.className='warning'}
    }
    if(!log.isConnected||!$('modal').open)return
    $('panelTitle').textContent=count?'Import complete':'Check files and permissions'
    log.append(button('View library',async()=>{await dismissPanel();await shelf()},true))
  },true)
  panel('Import publications',el('h2',quantity(files.length,'file')),el('p','Metadata is extracted here. No external service receives file contents.'),allow.label,host.label,extra,consent)
}

async function preferences(){
  await dismissPanel()
  const root=switchPage('settings')
  root.append(el('h1','Settings'))
  const [cap,x]=await Promise.all([request('capabilities'),request('owner/providers')])
  if(!root.isConnected)return
  profile=cap
  const enabled=cap.sources.filter(s=>s.configured)
  root.append(el('h2','Sources'),el('p',cap.metadata_only?'This installation supports local text and CSL-JSON only.':cap.network?enabled.map(s=>providerName(s.id)).join(' · '):'Local only. Start the full application with the sources you want to use.'),
    el('p','No payable provider usage. Session inputs expire after 15 minutes. A server operator can read them.'))
  if(!cap.metadata_only&&!enabled.length)root.append(detail('Enable source connections',el('p','Add --connect arxiv,crossref,datacite to your next local start. Review provider terms before searching. No key is required for these sources.')))
  for(const src of enabled){
    const area=detail(providerName(src.id),el('p',src.operations.join(' · ')))
    const stop=check('Pause requests',!!x.ledger?.preferences?.[src.id]?.disabled)
    const rate=field('Maximum requests per second (0 uses the default)')
    const spacing=x.ledger?.preferences?.[src.id]?.spacing_ms
    rate.input.type='number';rate.input.value=spacing?1000/spacing:0;rate.input.min=0
    area.append(stop.label,rate.label,button('Review limits',async()=>{
      const input={provider:src.id,disabled:stop.input.checked,rate:+rate.value}
      const preview=await request('owner/source-limits',input)
      panel(providerName(src.id),el('p',preview.disabled?'Pause this source. Usage history is preserved.':'Apply this limit within source and installation restrictions. Usage history is preserved.'),button('Apply',async()=>{
        await request('owner/source-limits',{...input,confirm:preview.digest})
        await preferences()
      }))
    }))
    if(src.input!=='none'){
      const secret=field(src.input)
      secret.input.type='password';secret.input.autocomplete='off';secret.input.spellcheck=false
      const save=async action=>{
        const data={operation:crypto.randomUUID(),provider:src.id}
        if(action)data[action]=true;else data.value=secret.value
        secret.input.value=''
        try{await request('owner/connection-input',data)}finally{delete data.value}
        await preferences()
      }
      area.append(el('p',cap.inputs_until[src.id]?'Configured until '+cap.inputs_until[src.id]:'Not configured'),
        el('p',src.id==='pmc_id'?'Use only a registered public address. The converter includes this contact in its URL.':'Only this source receives the input.'),
        secret.label,row(button('Set or replace',()=>save()),button('Remove',()=>save('remove')),...(cap.runtime_inputs?[button('Use protected input',()=>save('load'))]:[])))
    }
    root.append(area)
  }
  root.append(detail('All source profiles',...cap.sources.map(s=>el('p',providerName(s.id)+' · '+s.reason+' · review ends '+s.expires))))
  root.append(el('h2','Agents and applications'),el('p','Use a dedicated library for a working agent. It can read every saved record and question.'),
    row(button('Application access',()=>authorizeApp()),button('Scheduled searches',savedWatches)))
  if(run)root.append(button('Share last snapshot',()=>manageReaders(x.lab)))
  root.append(el('h2','Usage and storage'))
  if(!x.history_available){root.append(el('p','Usage could not be verified. Preserve the data volume and check recovery instructions.','warning'));return}
  const remaining=x.ledger.remaining
  root.append(el('p',remaining.daily+' requests and '+(remaining.daily_bytes/1048576).toFixed(1)+' MiB remaining · resets '+x.ledger.reset))
  providerControls(x,root)
  root.append(detail('Advanced tools',button('Import correction notices',noticeImport)))
}

document.addEventListener('DOMContentLoaded',()=>{
  const more=$('more-tools')
  more.onclick=()=>more.setAttribute('aria-expanded',String(more.getAttribute('aria-expanded')!=='true'))
  $('home').onclick=act(home)
  $('back').onclick=act(()=>recentPage==='library'?shelf():recentPage==='activity'?activity():home())
  $('library').onclick=act(shelf)
  $('activity').onclick=act(activity)
  $('settings').onclick=act(preferences)
  document.addEventListener('dragover',event=>event.preventDefault())
  document.addEventListener('drop',event=>event.preventDefault())
})

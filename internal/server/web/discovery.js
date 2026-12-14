// SPDX-License-Identifier: Apache-2.0
'use strict'

function suggestion(id){
  const sources={
    openalex:'Broad work discovery and identifier resolution',
    crossref:'Deposited DOI metadata and status updates',
    trdizin:'Turkish national index',
    datacite:'Registered datasets and other research outputs',
    pubmed:'Health and biomedical literature',
    europepmc:'Life sciences and preprints',
    arxiv:'Computing and quantitative preprints',
    zenodo:'Deposited data and software',
    pmc_id:'Check which PMC edition an identifier refers to',
    pmc_cloud:'Check a public location for the selected edition',
    pmc:'Read the confirmed synthetic JATS copy',
    hn_search:'Topic leads from stories and comments',
    hn_official:'Inspect two specific discussion items',
    unpaywall:'Look up available locations without downloading',
    opencitations:'Citation links for an identified work',
    doaj:'Article directory · catalogue changes may lag by 30 days',
    oai_demo:'Example Field Institute · one fictional OAI-PMH collection',
    openaire:'Repository research outputs',
    github:'Public project leads',
    openml:'Machine learning datasets',
    stack:'Community questions and answers',
    discourse_demo:'Fictional public Discourse forum · thread and post references',
    nasa:'US agency releases',mit:'Institutional research announcements',trt:'Turkish science and technology news',
    tubitak:'Agriculture and forestry journal entries',w3c:'Announcements about standards'
  }
  return sources[id]||'Dated feed items in a limited publication window'
}

function discoveryPreview(profiles,scenario,plan,local){
  const b=plan.budget
  const picks=scenario.sources
  const excluded=profiles.sources.filter(p=>!picks.includes(p.id))
  const maxPages=plan.page_limit||(scenario.two_pages?2:1)
  const windowAction=scenario.window_action
  const linked=!!(scenario.from_edition||scenario.cloud_gap)
  const heading=linked?'Inspect a permitted copy':windowAction==='older'?'Include earlier publications':windowAction==='continue'?'Continue the selected window':'Fixture transport only'
  const restart=windowAction==='continue'&&plan.templates.some(t=>!t.query.page)
  const reason=p=>{
    const op=profiles.operations[p.id].operations.find(o=>o.fixture)
    return op?'not selected':p.condition
  }
  const shown=el('div')
  shown.setAttribute('aria-live','polite')
  shown.append(el('h3','Local matches'),...resultSamples(local.local))
  const confirm=button('Run simulation',async()=>{
    confirm.disabled=true
    try{await runDiscovery(scenario,plan,shown)}
    finally{confirm.disabled=false}
  },true)
  panel('Disclosure preview',el('h2',heading),
    ...(windowAction?[el('p',windowAction==='older'?'Add the 2023 publication interval for selected Crossref and OpenAlex searches. This separate bounded sample may miss late deposits.':'Read through Crossref page '+maxPages+' in the original date interval. The four-page ceiling leaves results unobserved.'),
      el('p','This creates a linked snapshot. Other covered pages stay in place. No file transfer or schedule is allowed.')]:[]),
    ...(restart?[el('p','The cursor expired. Restart from page one and count every page against the shared budget.','warning')]:[]),
    el('p','Authored responses only. No payment or external requests. Check the fixed search terms, identifiers and disclosure losses below.'),
    ...(scenario.resume?[el('p',quantity(plan.preserved_pages,'saved page')+' retained without another request. Check the first unread page for each remaining route. If its cursor expires, review a new preview before restarting the interval.')]:[]),
    el('p',quantity(b.initial_metadata,'initial metadata operation')+' · '+b.initial_units+' requested included units · '+quantity(b.confirmed_files,'confirmed file')),
    el('p','At most '+b.run_attempts+' metadata attempts and '+b.run_bytes+' decoded bytes within '+b.metadata_seconds+' seconds. Up to '+quantity(maxPages,'page')+' per approved search, subject to stricter route limits. Two retries for eligible transient failures and no automatic file retry.'),
    el('p','Today · '+b.daily_attempts+' attempts, '+b.daily_bytes+' bytes, '+b.included_units+' included units and '+quantity(b.file_slots,'file slot')+' left. Reset '+b.reset+'.'),
    ...(b.confirmed_files?[el('p','Separate file · up to '+b.file_limit+' decoded bytes in '+b.confirmation_seconds+' seconds for the selected edition.')]:[]),
    ...(plan.file_review?[copyDisclosure(plan.file_review,linked)]:[]),
    row(confirm,(windowAction||linked)?button('Back to snapshot',()=>$('modal').close()):button('Edit sources',()=>discoveryPicker(profiles,scenario))),shown,
    el('h3','Approved order for this preview'),
    el('p','Current windows share the ledger. Each estimate assumes this route runs alone. A balance check, outage, competing request or cancellation can reduce it. '+(scenario.cache?'Only complete anonymous OpenAlex and Crossref fixture pages are eligible for temporary reuse. Refresh always checks again and may return a gap.':'Metadata reuse is off for this run.')),
    detail('Excluded sources · '+excluded.length,...excluded.map(p=>el('p',p.id+' · '+reason(p)))))
  for(const [i,t] of plan.templates.entries()){
    const w=plan.windows[i]
    const q=t.query
    const inspection=t.file&&plan.file_review?.file_action!=='transfer'
    const route=detail((i+1)+' · '+q.provider+' · '+q.operation+' · page '+((q.page||0)+1)+(q.language?' · '+q.language:'')+(q.tag?' · '+q.tag:''),
      el('p',suggestion(q.provider)),
      ...(inspection?[el('p',w.stop+' · no file request')]:[
      el('code','https://'+t.host+t.path+'\n'+JSON.stringify(t.parameters||{},null,2)),
      el('p','Mapped by '+t.mapper+' · '+t.credits+' included units · '+w.response_bytes+' bytes per response.'),
      el('p','Pool · '+w.pool+' up to '+w.pool_cap+' · '+w.spacing_ms+' ms between starts.'),
      el('p','Currently '+quantity(w.starts,'start')+' · '+w.stop+(w.earliest?' · earliest '+w.earliest:''),w.starts?'':'warning')]))
    if(q.operation==='feed'){
      route.append(el('p','One fixed URL. No search terms sent. Filter titles and categories here. At most 100 entries, six hours between checks.'))
      if(scenario.base)route.append(el('p','Revalidate a matching authorized sample. The check counts even when nothing changed.'))
    }
    if(q.provider==='pmc_id')route.append(el('p','Identifier check only. Verify the version and manuscript status. No real contact details or response data are sent.'))
    if(q.provider==='pmc_cloud')route.append(el('p',q.operation==='locate'?'Review the exact version, license, reported status and historical scan flag. Availability alone grants no file rights.':'Only the approved object can be read. Ignore any other links and verify the full file digest.'))
    if(q.provider==='pmc')route.append(el('p','Check the pmc-open record, edition and rights before extracting a passage. An author manuscript requires its own review.'))
    if(q.provider==='oai_demo'){
      const note={
        identify:'Verify the institute, daily granularity and deletion policy first.',
        sets:'Only the Canopy observations set is eligible.',
        resolve:'Check the named entry in the selected set. No article request.',
        pages:'Match titles and subjects locally. A datestamp refers to a catalog change. It cannot establish publication.'
      }
      route.append(el('p',note[q.operation]))
    }
    if(q.provider==='discourse_demo'){
      route.append(el('p','Public RSS example. Only the instance, public IDs, posting dates, language and links are kept. A missing feed leaves a gap.'))
    }
    if(['openalex','crossref'].includes(q.provider)){
      if(q.operation==='search')route.append(el('p',q.provider==='crossref'?(q.tag==='title'?'Title fields only.':'Bibliographic search. Review phrase and Boolean loss.'):(q.tag==='title_abstract'?'Title and abstract only.':'May include a full-text mention.')))
      else if(q.operation==='locate')route.append(el('p','Check a secondary DOI against the reported work locations. No file transfer.'))
      else if(q.id==='10.0000/notice')route.append(el('p','Check the correction notice. Only an exact affected deposit can receive a warning.'))
      else if(q.id!=='W100')route.append(el('p','Identifier lookup · no terms sent. A matching notice can update the affected metadata record.'))
    }
    if(q.provider==='hn_search'){
      route.append(el('p','Algolia · '+q.tag+' creation time · UTC '+q.from+' to '+q.to+'. Up to two pages of 25. English example only. An empty index window is inconclusive.'))
    }
    if(q.provider==='hn_official'){
      route.append(el('p','Official HN v0 · item '+q.id+'. Pointer and creation time only. Threads need a separate preview.'))
    }
    if(q.provider==='stack'){
      route.append(el('p','Stack Exchange Network · Stack Overflow. This example keeps post identifiers and activity facts only.'))
      if(q.operation!=='answers')route.append(el('p',(q.clock==='updated'?'Last activity':'Creation time')+' · UTC '+q.from+' to '+q.to+'. At most one host start fits. Revisit missing languages separately.'))
    }
    if(q.provider==='github'){
      route.append(el('p','Public metadata only · REST 2026-03-10 · no authentication, source files or assets.'))
      if(q.operation==='releases'&&scenario.base)route.append(el('p','An unchanged response needs a matching authorized release and a validated modification date. Each check uses an attempt.'))
      if(q.operation==='tag')route.append(el('p','The tag check needs the selected release and a new 120-second host window. Resume it separately.'))
    }
    if(q.provider==='openaire')route.append(el('p','Only one start fits the discovery deadline. A refresh checks the DOI first. Resume missing searches separately after the host cooldown.'))
    if(q.provider==='openml')route.append(el('p',q.operation==='resolve'?'Recheck the public dataset ID for deactivation.':'One exact dataset name and tag. The same selector covers both language variants. An upload date says when this version was deposited.'))
    if(q.provider==='unpaywall')route.append(el('p','DOI only. A live request would need contact information and separate rights review. This simulation stores no copy details or new paper.'))
    if(q.provider==='pubmed')route.append(el('p',q.operation==='search'?'ESearch selects IDs only. Check the translated terms before interpreting any result.':'Read citation facts only if the selected IDs match this exact batch. Abstracts and files stay excluded.'))
    if(t.loss)route.append(el('p',t.loss,'warning'))
    if(q.provider==='openalex'&&q.operation==='search')
      route.append(el('p',(w.stop==='included balance'?'The initial identifier lookup may establish an included balance. ':'')+'Search is skipped unless enough units are verified.'))
    if(q.provider==='europepmc'&&q.clock==='first_index')route.append(el('p','A newly indexed record may have appeared in print much earlier. This window checks deposits.'))
    if(q.provider==='trdizin'&&q.operation==='resolve')route.append(el('p','Recheck the original article by DOI. A separate correction remains a notice.'))
    if(['datacite','zenodo'].includes(q.provider)){
      if(q.operation==='resolve')route.append(el('p','Recheck the pinned version. New versions keep their own identifiers.'))
      if(q.clock==='updated')route.append(el('p','Modified records can have earlier publication dates. Each license needs a separate file review.'))
    }
    if(q.provider==='datacite'&&q.clock==='publication')route.append(el('p','Year precision · publication years '+q.from.slice(0,4)+' to '+q.to.slice(0,4)+'. Registration and update times are separate.'))
    else if(q.provider==='trdizin'&&q.from)route.append(el('p','Year precision · publication years '+q.from.slice(0,4)+' to '+q.to.slice(0,4)+'. A query language places no restriction on publication language.'))
    else if(q.from||q.to)route.append(el('p','Day precision · '+(q.from||'unknown')+' to '+(q.to||'unknown')+' · '+(q.clock||'source date')))
    $('panel').append(route)
  }
  $('modal').scrollTop=0
}

function resultSamples(items){
  if(!items?.length)return [el('p','No accessible titles in this sample.')]
  return items.map(h=>el('p',[h.title,h.lane,h.language,h.date||'undated'].filter(Boolean).join(' · ')))
}

async function runDiscovery(scenario,plan,shown){
  const controller=new AbortController()
  const cancel=()=>controller.abort()
  const stop=button('Stop discovery',cancel)
  const pages=el('section'),summary=el('p','Reading the first approved page…')
  summary.setAttribute('role','status')
  panel('Discovery in progress',el('h2','Provisional results'),el('p','The first five accessible titles per page are shown. Ranking and coverage are final only after a snapshot closes.'),
    row(stop,summary),shown,pages)
  $('modal').scrollTop=0
  $('modal').addEventListener('close',cancel,{once:true})
  let seen=0,timer,finished=false
  const check=async()=>{
    if(finished||controller.signal.aborted)return
    try{
      const v=await request('owner/discovery',undefined,'GET',controller.signal)
      if(finished||v.state!=='provisional'||v.digest!==plan.digest||!pages.isConnected)return
      shown.replaceChildren(el('h3','Local matches'),...resultSamples(v.local))
      if(seen===v.pages.length)return
      for(const c of v.pages.slice(seen)){
        const item=detail([c.source,c.operation,'page '+c.page,c.state].join(' · '),
          el('p',quantity(c.observed,'observation')+' · '+quantity(c.attempts,'attempt')+(c.reason?' · '+c.reason:'')),...resultSamples(c.items))
        item.open=seen===0&&c.items.length>0
        pages.append(item)
      }
      seen=v.pages.length
      summary.textContent=quantity(seen,'page')+' checked · '+quantity(v.pages.reduce((n,c)=>n+c.attempts,0),'attempt')
    }catch(e){
      if(!controller.signal.aborted)summary.textContent='Page progress unavailable. Waiting for the final snapshot.'
    }finally{
      if(!finished&&!controller.signal.aborted)timer=setTimeout(check,1800)
    }
  }
  timer=setTimeout(check,250)
  let x
  try{
    x=await request('simulations',{scenario,confirm:plan.digest},'POST',controller.signal)
  }catch(e){
    if(e.name!=='AbortError')throw e
    const text='Discovery stopped. Open Library to inspect any saved progress. No automatic retry.'
    if($('modal').open)panel('Cancellation requested',el('p',text))
    else $('message').textContent=text
    return
  }finally{
    finished=true
    clearTimeout(timer)
    $('modal').removeEventListener('close',cancel)
  }
  // Keep the preceding snapshot inert until the saved run has actually
  // rendered. A delayed lookup cannot replace a newer navigation or open
  // transient details after the owner has dismissed this view.
  const dialog=$('modal'),ticket=navigation
  const active=()=>dialog.open&&pages.isConnected&&!controller.signal.aborted
  if(!active())return
  stop.disabled=true
  summary.textContent='Snapshot saved. Opening the new results…'
  try{
    const saved=await request('searches/'+x.question)
    if(!active()||navigation!==ticket)return
    await openQuestion(saved,x.run)
  }catch(e){
    if(!active())return
    summary.textContent='Snapshot saved. Reopen it from Library to try again.'
    throw e
  }
  if(!active()||run?.id!==x.run)return
  // Move keyboard focus as the dialog closes. Waiting for the queued
  // close event first could steal focus from a subsequent interaction.
  const closed=dismissPanel()
  if(run.mode==='copy'&&!dialog.open)$('reader').focus()
  await closed
  if(run?.id!==x.run||dialog.open)return
  if(x.location_review)showLocations(x.location_review)
  else if(x.transient==='discarded')$('message').textContent='The earlier location check was discarded. A new lookup needs another preview.'
}

function showLocations(review){
  const output=el('section')
  output.append(el('p','Reported status · '+review.status+' · Last provider update · '+(review.reported_update||'unknown')))
  for(const item of review.copies){
    const version={submittedVersion:'Submitted copy',acceptedVersion:'Accepted manuscript',publishedVersion:'Published version'}[item.version]
    output.append(el('h3',version+' · '+item.host_type),
      el('p','Reported license · '+item.license+(item.preferred?' · Provider preference':'')),
      el('p',item.pdf_reported?'PDF reported · no download':'No PDF link reported'))
  }
  if(!review.copies.length)output.append(el('p','No available copies reported by this source. Other locations may exist.'))
  const dialog=$('modal')
  const close=()=>{if(output.isConnected){output.replaceChildren();dialog.close()}}
  panel('Location review',el('h2','Possible copies · synthetic example'),
    el('p','Check the edition and license at the source. Availability grants no permission to fetch, retain or share a paper.'),
    output,el('p','This view closes after one minute. Only the lookup status stays in the library.'),button('Close and discard',close,true))
  const timer=setTimeout(close,60000)
  window.addEventListener('pagehide',close,{once:true})
  dialog.addEventListener('close',()=>{
    clearTimeout(timer)
    output.replaceChildren()
    window.removeEventListener('pagehide',close)
  },{once:true})
}

async function discoveryPicker(profiles,draft){
  const baseline=['openalex','crossref','hn_search','hn_official','mit','trt','nasa','datacite','pmc_cloud']
  const resume=run?.mode==='simulation'
  const ids=Object.keys(profiles.operations).filter(id=>id!=='crossref_polite'&&id!=='notice_csv'&&profiles.operations[id].operations.some(op=>op.fixture))
  const order=[...(draft?.sources||(resume?question.sources:baseline))]
  ids.sort((a,b)=>Number(a==='pmc')-Number(b==='pmc'))
  const toggle=(name,checked=false)=>{
    const f=field(name)
    f.input.type='checkbox'
    f.input.checked=checked
    return f
  }
  const sources=ids.map(id=>[id,toggle(id==='pmc'?'Confirm one CC0 synthetic JATS download · PMC100.2':id,(id!=='pmc'||!!draft?.copy)&&order.includes(id))])
  const academic=field('Academic lookup',[])
  for(const [value,label] of Object.entries({'':'Topic and publication dates',fields:'Title in Crossref · title and abstract in OpenAlex',doi:'Journal DOI · 10.0000/plot-a',location:'OpenAlex secondary DOI · 10.0000/preprint-a',notice:'Crossref notice DOI · 10.0000/notice'}))
    academic.input.add(new Option(label,value))
  academic.input.value=draft?.academic??(resume?question.protocol.academic||'':'')
  const archiveID=field('PMC identifier',[])
  for(const [value,label] of Object.entries({'':'DOI · 10.0000/plot-a',pmid:'PMID · 31001',pmcid:'PMCID · PMC100',edition:'Version · PMC100.2',mid:'Manuscript · NIHMS100 · no file'}))
    archiveID.input.add(new Option(label,value))
  archiveID.input.value=draft?.archive_id??(resume?question.protocol.archive_id||'':'')
  const collection=field('Repository collection',[])
  for(const [value,label] of Object.entries({'':'Canopy observations · record updates',record:'Record 701 in Canopy observations'}))
    collection.input.add(new Option(label,value))
  collection.input.value=draft?.collection||(resume&&question.protocol.collection)||''
  const forum=field('Discourse example',[])
  for(const [value,label] of Object.entries({'':'Latest topics',category:'Instruments category',tag:'Temperature tag',topic:'Posts in topic 71'}))
    forum.input.add(new Option(label,value))
  forum.input.value=draft?.forum||(resume&&question.protocol.forum)||''
  const stack=field('Stack Overflow example',[])
  for(const [value,label] of Object.entries({'':'Recent activity · python tag',title:'Title and creation date · python tag',answers:'Answers to question 103'}))
    stack.input.add(new Option(label,value))
  stack.input.value=draft?.stack||(resume&&question.protocol.stack)||''
  const project=field('Public project example',[])
  for(const [value,label] of Object.entries({'':'Repositories by topic',issues:'Issues in example/demo',since:'Recent issue updates in example/demo',releases:'Releases of example/demo',pin:'Release and tag of example/demo'}))
    project.input.add(new Option(label,value))
  project.input.value=draft?.project||(resume&&question.protocol.project)||''
  const outage=field('Simulate an outage',['none',...ids])
  const bilingual=toggle('Review English and Turkish variants',draft?.bilingual??(resume&&question.protocol.bilingual==='true'))
  const reuse=toggle('Allow temporary reuse of complete OpenAlex and Crossref fixture metadata',draft?.cache)
  const extended=toggle('Try 201 Crossref deposits and a four-page limit',draft?.extended??(resume&&question.protocol.extended==='true'))
  const pages=toggle('Follow a second page of results',draft?.two_pages??(resume&&question.protocol.two_pages==='true'))
  const gap=field('Interrupt page two',['none','crossref','hn_search','doaj','oai_demo'])
  const cloud=toggle('Confirm one CC0 synthetic Cloud PDF · PMC100.2',draft?.cloud_copy)
  const changed=toggle('Simulate changed PDF bytes at the same location',draft?.changed_pdf)
  if(draft){outage.input.value=draft.outages[0]||'none';gap.input.value=draft.page_gap||'none'}
  const priorities=el('div')
  const updateOrder=()=>{
    const chosen=sources.filter(([,f])=>f.input.checked).map(([id])=>id)
    for(const id of chosen)if(!order.includes(id))order.push(id)
    for(let i=order.length-1;i>=0;i--)if(!chosen.includes(order[i]))order.splice(i,1)
    academic.label.hidden=!order.some(id=>['openalex','crossref'].includes(id))
    archiveID.label.hidden=!order.includes('pmc_id')
    collection.label.hidden=!order.includes('oai_demo')
    forum.label.hidden=!order.includes('discourse_demo')
    stack.label.hidden=!order.includes('stack')
    project.label.hidden=!order.includes('github')
    priorities.replaceChildren()
    for(const [i,id] of order.entries()){
      const up=button('Prioritize '+id,()=>{
        order.splice(i,1)
        order.unshift(id)
        updateOrder()
        priorities.querySelector('button:not(:disabled)')?.focus()
      })
      up.disabled=i===0
      priorities.append(row(up,el('p',suggestion(id))))
    }
  }
  for(const [,f] of sources)f.input.onchange=updateOrder
  updateOrder()
  const preview=async retry=>{
    if(reuse.input.checked&&!order.some(id=>['crossref','openalex'].includes(id)))throw Error('Temporary reuse needs OpenAlex or Crossref. Uncheck it or select a supported source.')
    if(extended.input.checked&&!order.includes('crossref'))throw Error('Select Crossref for the 201-deposit example.')
    const scenario={archive_id:archiveID.label.hidden?'':archiveID.value,academic:academic.label.hidden?'':academic.value,collection:order.includes('oai_demo')?collection.value:'',forum:order.includes('discourse_demo')?forum.value:'',stack:order.includes('stack')?stack.value:'',project:order.includes('github')?project.value:'',extended:extended.input.checked,cache:reuse.input.checked,sources:[...order],outages:outage.value==='none'?[]:[outage.value],copy:order.includes('pmc'),cloud_copy:cloud.input.checked,changed_pdf:changed.input.checked,two_pages:pages.input.checked,page_gap:gap.value==='none'?'':gap.value,bilingual:bilingual.input.checked,base:resume?run.id:'',resume:retry}
    if(!order.length)throw Error('Select at least one source.')
    if(scenario.academic==='location'&&(!order.includes('openalex')||order.includes('crossref')))throw Error('For this location lookup select OpenAlex and clear Crossref.')
    if(scenario.academic==='notice'&&(!order.includes('crossref')||order.includes('openalex')))throw Error('For a notice DOI select Crossref and clear OpenAlex.')
    if(['location','notice'].includes(scenario.academic)&&scenario.cache)throw Error('Individual notice and location checks cannot use temporary pages.')
    if(['doi','location','notice'].includes(scenario.academic)&&(scenario.extended||scenario.page_gap==='crossref'))throw Error('A single DOI has no result pages. Clear the Crossref page options.')
    if(scenario.archive_id==='mid'&&(scenario.copy||order.includes('pmc_cloud')))throw Error('This example manuscript has no approved copy. Clear the JATS and Cloud options to check its identifier.')
    if(scenario.copy&&scenario.cloud_copy)throw Error('Choose a single permitted copy per confirmation.')
    if(scenario.cloud_copy&&!order.includes('pmc_cloud'))throw Error('Select pmc_cloud to check the location before a PDF download.')
    if(scenario.page_gap&&!scenario.two_pages)throw Error('Select Follow a second page of results to simulate this interruption.')
    if(scenario.page_gap&&!order.includes(scenario.page_gap))throw Error('Choose a selected source for the page interruption.')
    if(scenario.page_gap==='oai_demo'&&scenario.collection==='record')throw Error('Choose a collection window to interrupt page two. Record 701 is a single lookup.')
    if(scenario.outages.some(id=>!order.includes(id)))throw Error('Choose a selected source for the simulated outage.')
    const plan=await request('simulations',{scenario})
    const local=await request('owner/discovery')
    if(local.digest!==plan.digest)throw Error('Preview expired. Check the sources again.')
    discoveryPreview(profiles,scenario,plan,local)
  }
  const buttons=row(button('Preview selected routes',()=>preview(false),true))
  if(resume)buttons.append(button('Preview gap recovery',()=>preview(true)))
  panel('Discovery simulator',el('h2','Shade and canopy temperature'),el('p','Uses fixed public example terms only. Private questions stay in this library. Alter the source set or simulate an interruption.'),el('p','Three feeds and nine flexible metadata attempts fit in this run. Extra routes appear as coverage gaps. Choose at most one file. Each new download needs explicit consent.'),
    row(...sources.filter(([id])=>baseline.includes(id)).map(([,f])=>f.label)),academic.label,
    detail('Additional source fixtures',...sources.filter(([id])=>id!=='pmc'&&!baseline.includes(id)).map(([,f])=>f.label),archiveID.label,project.label,stack.label,forum.label,collection.label),
    ...sources.filter(([id])=>id==='pmc').map(([,f])=>f.label),cloud.label,
    detail('Source order and purpose',priorities),
    detail('Simulation options',bilingual.label,pages.label,extended.label,gap.label,changed.label,outage.label,reuse.label,el('p','Reuse is off by default. Eligible fields stay in memory for up to one hour or a shorter policy limit. Refresh and recovery require a new check. Discard temporary pages under Settings.')),buttons)
  $('modal').scrollTop=0
}

function windowActions(snapshot,q,out){
  const opt=snapshot.manual_window||{}
  const targets=q.sources.filter(id=>id==='crossref'||id==='openalex')
  if(!targets.length||['doi','location','notice'].includes(q.protocol.academic))return
  const bar=row()
  const capped=c=>c.source==='crossref'&&c.status==='partial'&&c.next&&
    ['outside approved page range','four-page limit · results remain'].includes(c.reason)
  const gaps=snapshot.sources.filter(c=>!['ok','empty'].includes(c.status)&&!capped(c))
  const ticket=navigation
  let busy=false
  async function preview(action){
    if(busy||ticket!==navigation)return
    busy=true
    const scenario={archive_id:q.protocol.archive_id||'',academic:q.protocol.academic||'',collection:q.protocol.collection||'',forum:q.protocol.forum||'',stack:q.protocol.stack||'',project:q.protocol.project||'',sources:q.sources,base:snapshot.id,resume:true,window_action:action,
      bilingual:q.protocol.bilingual==='true',two_pages:q.protocol.two_pages==='true',
      extended:q.protocol.extended==='true'}
    try{
      const profiles=await request('providers')
      if(ticket!==navigation)return
      const plan=await request('simulations',{scenario})
      const local=await request('owner/discovery')
      if(ticket!==navigation)return
      if(local.digest!==plan.digest||plan.budget.confirmed_files)throw Error('Scope changed. Check the saved source policies and current allowance.')
      discoveryPreview(profiles,scenario,plan,local)
    }finally{busy=false}
  }
  if(opt.older)bar.append(el('p','Includes the 2023 publication sample.'))
  if(opt.extended){
    const pages=snapshot.sources.filter(c=>c.source==='crossref'&&c.clock==='publication'&&c.operation==='search')
    const count=pages.reduce((sum,c)=>sum+(c.observed||0),0)
    const total=pages[0]?.total
    const note=q.protocol.bilingual==='true'?count+' observations across two variants':count+' of '+(total??'unknown')+' reported deposits observed'
    bar.append(el('p','Crossref · '+note+(opt.depth===4?' · four-page limit reached':''),'warning'))
  }
  if(gaps.length){
    bar.append(el('p','Recover missing operations in Simulate discovery before expanding the date or page range.'))
  }else{
    if(opt.extended&&opt.depth<4&&snapshot.sources.some(capped))
      bar.append(button('Continue this window',()=>preview('continue')))
    if(!opt.older)bar.append(button('Include older records',()=>preview('older')))
  }
  out.append(bar)
}

function projectDetails(out,h){
  if(h.source!=='github')return
  const rows=(run?.observations||[]).filter(o=>o.edition===h.edition&&o.provider==='github')
  const f=rows.find(o=>o.kind!=='tag')?.fields
  if(!f?.project)return
  const section=detail('Public project record',
    el('p','GitHub · '+f.project+' · '+f.project_state),
    el('p','Source ID · '+f.project_id))
  if(f.issue_number)section.append(el('p','Issue #'+f.issue_number+' · Pull requests excluded'))
  if(f.date)section.append(el('p',(f.tag?'Published':'Created')+' · '+f.date))
  if(f.updated)section.append(el('p','Updated · '+f.updated))
  if(f.reported_license)section.append(el('p','Reported license · '+f.reported_license+' · Check the applicable files separately.'))
  if(f.archive_reference)section.append(el('p','Declared archive DOI · '+f.archive_reference+' · Match to this version requires review.'))
  if(f.tag){
    section.append(el('p','Release tag · '+f.tag),el('p','Reported target · '+f.target))
    const match=rows.find(o=>o.kind==='tag'&&o.fields?.project===f.project&&o.fields.tag===f.tag)
    if(match?.fields.commit)section.append(el('p','Commit at observation · '+match.fields.commit),el('p','Observed · '+match.captured))
    else if(match?.fields.tag_object)section.append(el('p','Annotated tag object · '+match.fields.tag_object),el('p','Commit unresolved. Further review required.','warning'))
    else section.append(el('p','Commit unresolved. A release target can be a branch.','warning'))
    if(!match&&run.sources.some(c=>c.source==='github'&&c.operation==='tag'&&c.status!=='ok'))
      section.append(el('p','Tag lookup pending. Review the host cooldown in Providers, then choose Preview gap recovery.'))
  }
  section.append(el('p','Only a pointer and synthetic change facts are shown. No repository content or release assets were fetched.'))
  out.append(section)
}
function productDetails(out,h) {
  if(h.source!=='openaire')return
  const facts=run?.observations?.find(o=>o.edition===h.edition&&o.provider===h.source&&o.fields?.product_id)?.fields
  if(!facts)return
  const section=detail('Graph product and copies',
    el('p','OpenAIRE Graph · '+facts.product_id+' · '+facts.product_type),
    el('p','Product date · '+(facts.date||'Unavailable')+' · This can be the earliest of several versions.'),
    el('p','Collected · '+(facts.collected||'Unavailable')),
    el('p','Authors · '+(facts.authors||'Unavailable')),
    el('p','Sources · '+(facts.repositories||'Unavailable')),
    el('p','These are reported locations only. Inspect a permitted edition before citing its text.'))
  let copies
  try{copies=JSON.parse(facts.instances||'[]')}catch{}
  if(!Array.isArray(copies)||!copies.length||copies.length>12){
    section.append(el('p','Individual copies unavailable.'))
  }else{
    for(const copy of copies){
      if(!copy||typeof copy!=='object')continue
      section.append(el('p',(copy.source||'Unknown host')+' · '+(copy.date||'Unknown date')))
      if(Array.isArray(copy.links))for(const link of copy.links.slice(0,8)){
        if(typeof link==='string')section.append(el('p',link))
      }
    }
  }
  out.append(section)
}
function depositFacts(h) {
  if(!['datacite','zenodo','openml'].includes(h.source))return
  return run?.observations?.find(o=>o.edition===h.edition&&o.provider===h.source&&(o.fields?.resource_type||o.fields?.dataset_id))?.fields
}
function depositDetails(out,h) {
  const f=depositFacts(h)
  if(!f)return
  if(h.source==='openml'){
    out.append(el('p','OpenML status · '+f.status,f.status==='deactivated'?'warning':''),detail('Dataset details',
      el('p','Dataset ID · '+h.native+' · Version '+f.version),
      el('p','Uploaded · '+(f.upload||'Unavailable')+' · Publication date unknown'),
      el('p','Creator · '+(f.creators||'Unavailable')),el('p','Tags · '+(f.tags||'Unavailable')),
      el('p','Reported license · '+(f.license||'Unavailable')),
      el('p','Paper link · '+(f.paper_link||'Unavailable')),
      el('p','Metadata only. The data and run files stay outside this library.')))
    return
  }
  const section=detail('Version and related records',
    el('p',[f.resource_type,f.version?'Version '+f.version:'Version unavailable',f.state,f.access].filter(Boolean).join(' · ')),
    el('p','Record · '+h.native),el('p','Version DOI · '+(f.doi||'Unavailable')))
  const names={
    creators:'Creators',concept_doi:'Concept DOI',parent_record:'Parent record',version_of:'Version of',
    publication:'Reported publication',created:'Created',registered:'Registered',updated:'Updated',
    license:'Reported resource license',omitted_identifiers:'Other identifiers omitted'
  }
  for(const [key,label] of Object.entries(names))if(f[key])section.append(el('p',label+' · '+f[key]))
  section.append(el('p','The license is recorded for review. No file was requested. A shared parent or citation adds no independent confirmation.'))
  const jump=item=>()=>{
    filterLane('all')
    return inspect(item,true)
  }
  for(const other of hits.filter(v=>v.lane===h.lane&&v.family===h.family&&v.source===h.source&&v.edition!==h.edition)){
    const facts=depositFacts(other)
    section.append(button('Inspect '+(facts?.version?'version '+facts.version:'other edition')+' · '+other.native,jump(other)))
  }
  if(f.relationships){
    let links=[]
    try{links=JSON.parse(f.relationships)}catch{section.append(el('p','Relationship details unavailable.','warning'))}
    if(Array.isArray(links))for(const link of links){
      if(!link?.doi||!link.kind||typeof link.doi!=='string')continue
      const labels={issupplementto:'Supplements',issupplementedby:'Supplemented by',isversionof:'Version of',iscitedby:'Cited by'}
      if(link.kind==='IsVersionOf'&&f.version_of===link.doi)continue
      section.append(el('p',(labels[String(link.kind).toLowerCase()]||link.kind)+' · '+link.doi))
      // Exact identifiers in this snapshot only. Do not resolve a link online.
      for(const target of hits.filter(v=>v.source==='crossref'&&v.native===link.doi))
        section.append(button('Inspect linked record · '+target.title,jump(target)))
    }
  }
  out.append(section)
}

function academicDetails(out,h){
  if(!['openalex','crossref'].includes(h.source))return
  const obs=run?.observations?.find(o=>o.edition===h.edition&&o.provider===h.source)
  const f=obs?.fields
  if(!f?.publication_type&&!f?.work_id&&!f?.doi)return
  const work=h.source==='openalex'
  const section=detail(work?'OpenAlex work and locations':'Crossref deposit and notices')
  const show=(label,value)=>{if(value)section.append(el('p',label+' · '+value))}
  const rows=key=>{
    if(!f[key])return []
    try{
      const items=JSON.parse(f[key])
      if(Array.isArray(items)&&items.every(v=>v&&typeof v==='object'))return items
    }catch{}
    section.append(el('p','Could not display '+key+'. Check the original observation.','warning'))
    return []
  }
  show('Authors',f.authors)
  show('Also titled',f.other_titles)
  show('Type',f.publication_type)
  show('Publication',(f.date||'unknown')+' · '+(obs.date_precision||'unknown')+' precision')
  if(f.requested_doi)show('Requested DOI',f.requested_doi+(f.doi_match?' · '+f.doi_match:''))
  if(work){
    show('Work ID',f.work_id)
    show('Work DOI',f.doi)
    show('PMID',f.pmid)
    show('PMCID',f.pmcid)
    show('Updated',f.updated)
    const answer=value=>value==='true'?'yes':value==='false'?'no':'unknown'
    section.append(el('p','Searchable full text · '+answer(f.searchable)+' · cached PDF · '+answer(f.cached_pdf)+' · cached TEI · '+answer(f.cached_tei)),
      el('p','OpenAlex retraction flag · '+answer(f.retraction_flag)+' · pulled · '+answer(f.pulled_flag)),
      el('p','A work can have several DOIs. Match the copy, version and rights before citing it. A full-text hit may be a mention. Cached files are excluded.'))
    const locations=rows('locations')
    section.append(el('h3','Locations · '+locations.length+' of '+(f.location_count||'unknown')))
    for(const item of locations){
      const label=[item.source||'Source unknown',item.version||'version unknown',item.doi===f.requested_doi||item.doi==='https://doi.org/'+f.requested_doi?'requested DOI':''].filter(Boolean).join(' · ')
      const loc=detail(label,el('p','Reported open · '+answer(item.open)+' · license · '+(item.license||'unknown')))
      if(item.doi)loc.append(el('p','Copy DOI · '+item.doi))
      if(item.landing)loc.append(el('p','Landing page'),el('code',item.landing))
      if(item.pdf)loc.append(el('p','Reported PDF'),el('code',item.pdf))
      section.append(loc)
    }
    if(!locations.length)section.append(el('p','No list supplied. Check the reported primary source in the field history.'))
  }else{
    show('Journal',f.journal)
    show('Publisher',f.publisher)
    show('Online',f.published_online)
    show('Print',f.published_print)
    show('Registered',f.registered)
    show('Deposited',f.deposited)
    show('Indexed',f.updated)
    show('Funders',f.funders)
    show('Reference DOIs',f.references)
    if(Number(f.references_omitted))show('References without a retained DOI',f.references_omitted)
    for(const item of rows('licenses'))section.append(el('p',['License reference',item.version,item.start].filter(Boolean).join(' · ')),el('code',item.url))
    for(const item of rows('content_links'))section.append(el('p',['Reported file',item.version,item.media,item.purpose].filter(Boolean).join(' · ')),el('code',item.url))
    if(Number(f.targets_omitted))show('Omitted links',f.targets_omitted)
    const changes=rows('notices')
    for(const n of changes){
      section.append(el('h3',n.type+' · '+(n.date||'date unknown')),el('p',n.direction+' · '+n.source),el('p','Affected DOI · '+n.affected),el('p','Notice DOI · '+n.notice))
      for(const target of hits.filter(v=>v.edition!==h.edition&&v.source==='crossref'&&[n.notice,n.affected].includes(v.native)))
        section.append(button('Inspect '+target.native,()=>inspect(target,true)))
    }
    if(!changes.length)section.append(el('p','No update relation in this observation. Other sources may have notices.'))
  }
  section.append(el('p','Synthetic metadata. Links are inert. Access labels and file references grant no right to fetch, quote or redistribute a paper.'))
  out.append(section)
}

function hnDetails(out,h){
  if(!['hn_search','hn_official'].includes(h.source))return
  const rows=(run?.observations||[]).filter(o=>o.edition===h.edition&&o.provider===h.source)
  const item=rows.at(-1), f=item?.fields
  if(!f?.item_id)return
  const section=detail('Hacker News item '+f.item_id,
    el('p',f.identity||'Identity unconfirmed'),
    el('p','Created · '+f.date+' · observed '+item.captured),
    el('p','Story · '+(f.story_id||'unknown')+' · immediate parent · '+(f.parent||(item.kind==='story'?'none':'unknown'))),
    el('p',item.rank_reason+(item.rank?' · position '+item.rank:'')))
  if(f.official_check)section.append(el('p','Official item read · '+f.official_check))
  if(f.ranked_children)section.append(el('p','Ranked children · '+f.ranked_children.split(',').join(', ')+'. This order does not establish chronology.'))
  if(f.parent){
    const parent=hits.find(v=>v.source==='hn_official'&&v.native===f.parent)
    if(parent)section.append(button('Inspect parent '+f.parent,()=>inspect(parent)))
  }
  section.append(el('p','Synthetic IDs. This permalink illustrates the format only.'),
    el('code',f.item_url))
  if(f.external)section.append(el('p','Separate external target'),el('code',f.external))
  section.append(el('p','Creation time does not establish publication or index time. Coverage and index lag are uncertain. Identity checks cannot verify wording. No post body saved. Discussion adds no independent trial.'))
  out.append(section)
}

function stackDetails(out,h){
  if(h.source!=='stack')return
  const row=(run?.observations||[]).find(o=>o.edition===h.edition&&o.provider==='stack')
  const f=row?.fields
  if(!f?.question_id)return
  const section=detail('Stack Overflow record',
    el('p','Stack Exchange Network · Stack Overflow · question '+f.question_id),
    el('p','Created · '+f.date),
    el('p','Last activity · '+f.updated))
  if(f.last_edit)section.append(el('p','Last edit · '+f.last_edit))
  if(f.answer_id){
    section.append(el('p','Answer '+f.answer_id+' · '+(f.is_accepted==='true'?'accepted':'no acceptance reported')))
  }else{
    section.append(el('p','Answers · '+f.answers),
      el('p','Marked answered · '+(f.answered==='true'?'yes':'no')),
      el('p','Accepted answer · '+(f.accepted_answer||'none reported')))
  }
  section.append(el('p','Reported post license · '+(f.license||'unknown')),
    el('p','Synthetic community pointer. No post text saved. A selected answer does not establish scientific support. Check the specific revision and attribution before any reuse.'))
  out.append(section)
}

function feedDetails(out,h){
  const o=(run?.observations||[]).find(v=>v.edition===h.edition&&v.provider===h.source&&v.fields?.feed_format)
  if(!o)return
  const f=o.fields
  const time=(label,key)=>{
    const raw=o.assertions?.[key]?.raw
    return el('p',label+' · '+(f[key]||'unknown')+(raw&&raw!==f[key]?' · reported as '+raw:''))
  }
  const section=detail('Feed entry',
    el('p',(f.publisher_role||'Publisher entry')+' · '+f.feed_format+' · '+(f.language||'language unreported')),
    el('code',f.feed),
    time(f.instance?'Created':'Published','date'),time(f.instance?'Latest activity':'Modified','updated'),
    el('p','First seen here · '+f.first_seen),
    el('p','Captured · '+o.captured),
    el('p','Local '+f.feed_match+' match · '+f.entry_key+' key'),
    el('p','Entry digest'),el('code',f.entry_hash))
  if(f.instance){
    section.append(el('p',f.instance+' · topic '+f.topic_id))
    if(f.post_id)section.append(el('p','Post ID '+f.post_id+' · position '+f.post_number+' in this topic'))
    section.append(el('p','The example keeps public identifiers. No participant names or post text saved.'))
  }
  if(f.mentioned_doi)section.append(el('p','Paper mentioned · '+f.mentioned_doi+' · verify separately. This news item is a separate source.'))
  if(f.specification)section.append(el('p','Announced document · '+f.reported_stage+' · '+f.specification_date),
    el('code',f.specification),el('p','Current status and effective dates remain unverified.'))
  section.append(el('p','Latest sample only. This discovery step did not fetch the article, attachments or related links.'))
  out.append(section)
}

function removedListings(receipt){
  return (receipt.catalog_records||[]).filter(x=>x.deleted).map(x=>'Record removed · '+x.identifier+' · '+x.datestamp).join(', ')
}

function instituteDetails(out,h){
  if(h.source!=='oai_demo')return
  const o=(run?.observations||[]).find(v=>v.edition===h.edition&&v.provider===h.source)
  if(!o?.fields?.oai_id)return
  const f=o.fields
  const section=detail('Catalog entry',
    el('p',f.institution+' · '+f.set),
    el('code',f.oai_id),
    el('p','Record datestamp · '+f.datestamp+' · '+f.granularity),
    el('p','Reported date · '+(f.date||'unknown')+' · publication date unverified'),
    el('p','Language · '+(f.language||'unreported')+' · local '+f.local_match+' match'),
    el('p','Deletion policy · '+f.deleted_record+' headers'),
    el('p','A removed listing gives no evidence of a paper retraction.'))
  if(f.reported_doi)section.append(el('p','Reported DOI · '+f.reported_doi+' · verify separately'))
  section.append(el('p','The title and subject were checked locally. No abstract or paper saved.'))
  out.append(section)
}

// A linked inspection starts with fresh disclosure and has no ambient
// authority to follow a location in an article or metadata response.
async function previewArchive(source,format,fallback=false){
  const ticket=navigation,reader=inspection
  const fileref=format==='pdf'?'pmc_cloud':'pmc'
  const sources=source?.source==='crossref'?['pmc_id',fileref]:[fileref]
  const scenario={sources,base:run.id,copy:format==='jats',cloud_copy:format==='pdf'}
  if(fallback)scenario.cloud_gap=true
  else scenario.from_edition=source.edition
  const valid=()=>ticket===navigation&&(fallback||reader===inspection)
  const profiles=await request('providers')
  if(!valid())return
  const plan=await request('simulations',{scenario})
  if(!valid())return
  const local=await request('owner/discovery')
  if(!valid())return
  if(!plan.file_review||!plan.digest||local.digest!==plan.digest)throw Error('The source or the preview changed. Review the current edition again.')
  discoveryPreview(profiles,scenario,plan,local)
}

function copyDisclosure(file,linked){
  const card=el('section',undefined,'copy-review')
  card.append(el('h3',file.format+' · '+file.pmcid),
    el('p',file.file_title+' · '+file.author),
    el('p','DOI · '+file.doi+' · '+file.resolution))
  if(file.source_title)card.append(el('p','Selected in '+file.source+' · '+file.source_title+' · '+file.source_authors))
  if(file.source_status)card.append(el('p','Source status · '+file.source_status,'warning'))
  if(file.file_action==='reuse')card.append(el('p','Local copy · '+file.stored_edition+' · '+file.stored_warning,'warning'),
    el('p','Recheck the saved bytes. This uses no download slot. If the local check fails, the file stays unavailable.'))
  if(file.file_action==='withhold')card.append(el('p','File withheld · withdrawal, conflicting editions or a failed local check. No transfer.','warning'))
  if(file.file_action==='transfer')card.append(el('p','One new file transfer requires confirmation.'))
  card.append(el('p',file.grant+' · '+file.bytes+' bytes'),
    el('code','Expected SHA-256 · '+file.sha256),
    el('p','Check the title, author and edition. A different version, unclear rights or a byte mismatch stops this copy. No earlier quotation or review transfers.'))
  if(linked)card.append(el('p','Keep earlier results and gaps. Only the listed archive requests can start. No unrelated searches will run.'))
  return card
}

function archiveReceipts(snapshot,host){
  const checks=snapshot.sources.filter(c=>c.pmc_check)
  for(const receipt of checks){
    const a=receipt.pmc_check
    const note=detail('Archive check · '+(a.pmcid||'unresolved')+(receipt.preserved?' · earlier snapshot':''),
      el('p',a.scope),el('p',[a.manuscript?'Manuscript':'Journal example',a.current,a.manuscript_id,a.license].filter(Boolean).join(' · ')),
      el('p',[a.pmid?'PMID '+a.pmid:'',a.doi?'DOI '+a.doi:''].filter(Boolean).join(' · ')))
    note.className='archive-facts'
    if(a.expected_sha256)note.append(el('code','Expected SHA-256 · '+a.expected_sha256))
    if(a.retracted||a.historical_ocr)note.append(el('p',a.retracted?'Reported retraction':'Historical scan','warning'))
    if(receipt.finished)note.append(el('p','Checked · '+receipt.finished))
    if(!hits.length)note.open=true
    host.append(note)
  }
  if(snapshot.mode==='copy'){
    host.append(el('p','Copy inspection · Previous results and gaps are preserved. Reopen the discovery to refresh the search.'),
      button('Back to earlier snapshot',()=>openQuestion(question,snapshot.base)))
  }
  if(!['copy','simulation'].includes(snapshot.mode)||snapshot.schedule||snapshot.sources.some(c=>c.source==='rights'&&c.status==='denied'))return
  const failed=snapshot.sources.some(c=>c.source==='pmc_cloud'&&['locate','pdf'].includes(c.operation)&&!['ok','empty'].includes(c.status))
  if(failed&&!snapshot.sources.some(c=>c.source==='pmc'&&c.operation==='jats')){
    host.append(el('p','Cloud coverage is incomplete. An independently reviewed synthetic JATS edition is available for comparison.'),
      button('Preview JATS alternative',()=>previewArchive(null,'jats',true)))
  }
}

function editionCopy(out,h,m){
  if(run.mode==='simulation'&&!run.schedule&&!run.sources.some(c=>c.source==='rights'&&c.status==='denied')&&!m.sha256&&h.study==='trial-A'&&
    (h.source==='openalex'&&m.native==='W100'||h.source==='crossref'&&m.native==='10.0000/plot-a')){
    out.append(detail('Inspect a permitted copy',
      el('p','Compare this record with PMC100.2. Only a confirmed synthetic example is eligible.'),
      row(button('Preview JATS copy',()=>previewArchive(h,'jats')),button('Preview PDF copy',()=>previewArchive(h,'pdf')))))
  }
  if(!['pmc','pmc_cloud'].includes(h.source))return
  const o=run.observations?.find(v=>v.edition===h.edition&&v.fields?.original_sha256===m.original)
  if(!o)return
  const f=o.fields
  const info=detail('Archive edition · '+f.pmcid,el('p',f.authors||f.citation),
    el('p','PMID · '+f.pmid+' · '+(f.manuscript==='true'?'Manuscript':'Journal version')),
    el('p','Reported license · '+f.license),el('p','Extraction · '+(m.tool||'unspecified')),
    el('code','File SHA-256 · '+f.original_sha256),el('code','Text SHA-256 · '+f.text_sha256))
  info.className='archive-facts'
  const linked=run.mode==='copy'&&run.copy_from&&hits.find(v=>v.edition===run.copy_from)
  if(linked)out.append(el('p','Selected from '+linked.source+' · '+linked.title+' · status at comparison · '+linked.status,'warning'),
    button('Inspect related record',()=>inspect(linked,true)))
  if(f.archive_datestamp)info.append(el('p','Archive datestamp · '+f.archive_datestamp+' · Publication · '+(f.date||m.date||'unknown')))
  if(f.reported_retracted)info.append(el('p','Archive retraction flag · '+f.reported_retracted+'. Check updates separately.'))
  out.append(info)
}

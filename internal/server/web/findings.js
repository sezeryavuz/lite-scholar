// SPDX-License-Identifier: Apache-2.0
'use strict'

function activePassages(h){
  const revised=new Set(events.map(v=>v.prior).filter(Boolean))
  return events.filter(v=>v.kind==='evidence'&&v.run===run.id&&v.edition===h.edition&&v.confirmed&&!revised.has(v.id))
}

function findingCitations(h,prior){
  const list=h?activePassages(h):[]
  const saved=prior?.evidence||[]
  const byID=new Map(list.map(v=>[v.id,v]))
  const missing=saved.filter(id=>!byID.has(id))
  const title=v=>[savedPassageLabel(v),v.locator.section,v.reviewer].filter(Boolean).join(' · ')
  const primary=field('Verified evidence',[])
  primary.input.add(new Option('No passage selected',''))
  for(const v of list)primary.input.add(new Option(title(v),v.id))
  const preview=el('div',undefined,'citation-preview')
  preview.setAttribute('aria-live','polite')
  const alternatives=detail('Cite additional passages')
  const choices=[]
  // Preserve the original order when changing just the interpretation.
  const ordered=[...new Set([...saved,...byID.keys()])].filter(id=>byID.has(id))
  if(byID.has(saved[0]))primary.input.value=saved[0]
  for(const id of ordered){
    const v=byID.get(id),check=field('Also cite '+title(v))
    check.input.type='checkbox'
    check.input.checked=saved.slice(1).includes(id)
    const group=el('div',undefined,'citation-option')
    group.append(check.label,el('p',v.quote))
    alternatives.append(group)
    choices.push({id,check:check.input,group})
  }
  const update=()=>{
    const v=byID.get(primary.value)
    preview.replaceChildren()
    if(v)preview.append(el('p',title(v)),el('mark',v.quote))
    for(const item of choices){
      item.group.hidden=item.id===primary.value
      if(item.group.hidden)item.check.checked=false
    }
    alternatives.hidden=!v||list.length<2
  }
  primary.input.onchange=update
  update()
  const nodes=[]
  if(list.length)nodes.push(primary.label,preview,alternatives)
  else if(h)nodes.push(el('p','No verified passage in this snapshot. Inspect the source before citing words from the body.'))
  const acknowledge=field('I reviewed the missing links and chose the citations again')
  if(missing.length){
    acknowledge.input.type='checkbox'
    nodes.push(el('p',quantity(missing.length,'earlier citation')+' revised or unavailable. This edit will use only the passages you select.','warning'),acknowledge.label)
  }
  return {nodes,selection(){
    if(missing.length&&!acknowledge.input.checked)throw Error('Review the unavailable citations before saving.')
    if(!primary.value)return []
    return [primary.value,...choices.filter(x=>x.check.checked&&x.id!==primary.value).map(x=>x.id)]
  }}
}

function editFinding(h,m,prior,returnToFindings=false){
  const ticket=navigation,revision=events.revision,snapshot=run.id
  if(prior&&(prior.run!==snapshot||prior.reviewer!=='owner'||prior.edition!==h?.edition))throw Error('Open the original snapshot with the original reviewer.')
  const options=['unresolved','unsupported']
  if(h){
    if(['research','data'].includes(h.lane)){
      options.push('supports','challenges','mixed')
      if(m?.abstract?.trim())options.push('abstract only')
    }else options.push('discussion')
  }
  const stance=field('Stance',options)
  const form=field('Writing mode',h?['interpretation','paraphrase']:['interpretation'])
  const words=field('Your interpretation','textarea'),reason=field('Rationale and limitations','textarea')
  const conditions=field('Conditions (optional)','textarea'),methods=field('Method assessment (optional)','textarea')
  const note=field('Private reviewer note (optional)','textarea')
  const citations=findingCitations(h,prior)
  const context=el('div',undefined,'finding-editor')
  conditions.input.placeholder='Population, setting, measurement, timing'
  methods.input.placeholder='What was checked? What remains uncertain?'
  if(prior){
    words.input.value=prior.claim
    reason.input.value=prior.reason
    conditions.input.value=prior.conditions||''
    methods.input.value=prior.methods||''
    note.input.value=prior.note||''
    stance.input.value=prior.stance
    form.input.value=prior.form||'interpretation'
    context.append(el('p','Revision of '+prior.id+' · '+prior.at+'. Earlier wording and citations stay in the history.'))
  }
  context.append(form.label,words.label,conditions.label,stance.label,...citations.nodes,reason.label,methods.label,
    el('p','A method note records your assessment. Independent scientific review remains separate.'),
    note.label,el('p','Private notes stay in the local review history and local export. The operator and authorized review readers can see them.'))
  const save=button(prior?'Save revision':'Save interpretation',async()=>{
    if(ticket!==navigation||snapshot!==run?.id||revision!==events.revision)throw Error('Review changed. Copy this draft before reopening the snapshot.')
    if(!words.value.trim()||!reason.value.trim())throw Error('Write a statement and explain the rationale and limitations.')
    if(!form.value||!stance.value)throw Error('Choose a writing mode and stance for this edition.')
    for(const [label,value,max] of [['Conditions',conditions.value,512],['Method assessment',methods.value,2048]]){
      if(new TextEncoder().encode(value.trim()).length>max)throw Error(label+' must fit within '+max+' UTF-8 bytes.')
    }
    const evidence=citations.selection()
    if(!evidence.length&&(form.value==='paraphrase'||['supports','challenges','mixed'].includes(stance.value)))throw Error('Choose a verified passage for this stance or paraphrase.')
    if(stance.value==='abstract only'&&evidence.length)throw Error('An abstract-only entry cannot cite a body passage.')
    if(save.disabled)return
    save.disabled=true
    try{
      await request('claims',{run:snapshot,edition:h?.edition,prior:prior?.id,form:form.value,stance:stance.value,
        claim:words.value,reason:reason.value,conditions:conditions.value.trim()||undefined,methods:methods.value.trim()||undefined,
        note:note.value||undefined,evidence})
    }finally{save.disabled=false}
    if(ticket!==navigation||!save.isConnected)return
    await dismissPanel()
    if(ticket!==navigation)return
    if(h)await edited(h,evidence[0],evidence.length?undefined:{noCitation:true})
    else await openRun(snapshot)
    if(returnToFindings&&run?.id===snapshot)await findings()
  },true)
  panel(prior?'Revise finding':'Finding',el('h2',h?h.title:'Finding without a source'),context,save)
  words.input.focus()
}

function findingCoverage(v){
  if(!v.run)return el('p','Original snapshot unknown. Coverage cannot be determined.','warning')
  if(v.run!==run.id){
    const jump=button('Open original snapshot',async()=>{
      const ticket=navigation
      const prior=await request('runs/'+encodeURIComponent(v.run)+'?limit=1')
      const q=await request('searches/'+encodeURIComponent(prior.question))
      if(ticket!==navigation||!jump.isConnected||prior.id!==v.run||q.id!==prior.question)return
      await dismissPanel()
      if(ticket!==navigation)return
      await openQuestion(q,prior.id)
      if(run?.id===prior.id)await findings()
    })
    return detail('From another snapshot · '+v.run,el('p','Check its coverage and capture dates before comparing.'),jump)
  }
  const gaps=run.sources.filter(s=>!['ok','empty'].includes(s.status))
  const partial=gaps.length||!run.coverage_complete
  const coverage=detail((partial?'Partial coverage':'Selected sources only')+' · '+quantity(run.sources.length,'source route'),
    el('p',run.id+' · '+run.created+' · '+run.mode+' · '+run.status),
    ...run.sources.map(s=>el('p',[s.source,s.operation,s.status,s.reason,s.checkpoint,
      quantity(s.attempts||0,'attempt'),quantity(s.observed||0,'observation'),s.frontier?.length?quantity(s.frontier.length,'pending item'):'',
      s.preserved?'retained from earlier coverage':''].filter(Boolean).join(' · '))))
  if(partial)coverage.className='incomplete-finding'
  return coverage
}

function findingHistory(v){
  const past=[],seen=new Set([v.id])
  while(v.prior&&!seen.has(v.prior)){
    seen.add(v.prior)
    const older=events.find(e=>e.id===v.prior&&e.kind==='claim'&&e.reviewer===v.reviewer&&e.run===v.run&&e.edition===v.edition)
    if(!older){
      past.push(el('p','Earlier entry unavailable. Check current permissions.','warning'))
      break
    }
    const step=el('section')
    step.append(el('small',older.stance+' · '+older.at),el('p',older.claim),el('p',older.reason))
    for(const [name,value] of [['Conditions',older.conditions],['Method note',older.methods],['Private note',older.note],['Citation IDs',older.evidence?.join(', ')]]){
      if(value)step.append(el('p',name+' · '+value))
    }
    past.push(step)
    v=older
  }
  return detail('Earlier wording · '+past.length,...past)
}

function findingCard(f,report){
  const v=f.claim,h=hits.find(x=>x.edition===v.edition)
  const article=el('section',undefined,'finding')
  const sameRun=v.run===run.id
  article.append(el('small',(v.form||'interpretation')+' · '+v.stance),el('h3',v.claim))
  if(v.conditions)article.append(el('p','Conditions · '+v.conditions,'conditions'))
  article.append(el('p',v.reason),findingCoverage(v))
  if(f.binding_issue)article.append(el('p','Finding needs review. '+f.binding_issue,'warning'))
  const meta=el('dl')
  const add=(key,value)=>meta.append(el('dt',key),el('dd',value))
  add('Reviewer',v.reviewer+' · '+v.at)
  if(h){
    const group=report.families?.find(g=>g.editions.includes(h.edition))
    const counts=report.citation_counts?.filter(x=>x.edition===v.edition)||[]
    add('Topic match',sameRun?h.why||'Not scored':'See original snapshot')
    add('Source',[h.source,h.lane,f.source_type].filter(Boolean).join(' · '))
    add('Edition',[f.edition_version,v.edition].filter(Boolean).join(' · '))
    add('Date',h.date||'Undated')
    if(h.lane==='research'){
      const units=[...new Set((report.families||[]).flatMap(g=>g.studies||[]))]
      const number=units.indexOf(f.study)+1
      const unit=number?'Unit '+number:'Linked unit'
      add('Study',f.study?[unit,h.study,f.in_reviewed_pair?'in a reviewed replication pair':'independence unconfirmed'].filter(Boolean).join(' · '):'Unassigned')
      add('Related reports',quantity(group?.editions.length||1,'edition')+' in this work family')
    }else add('Evidence role',h.lane==='data'?'Dataset or software input':'Context only')
    add('Method',v.methods?'Reviewer note · '+v.methods:f.method)
    add('Notice check',f.warning||'Unchecked')
    add('Popularity',!sameRun?'See original snapshot':counts.length?counts.map(c=>quantity(c.count,'citation')+' · Europe PMC · '+c.captured).join(' / '):'No count recorded')
    if(!['unchecked','stale'].includes(f.warning)&&!f.warning?.startsWith('no notice found as of ')){
      article.append(el('p','Historical reading. Check the current notice before using this finding.','warning'))
    }else if(f.warning==='stale')article.append(el('p','The previous notice check is out of date.','warning'))
  }
  if(h){
    if((v.evidence?.length||0)!==(f.verified?.length||0))article.append(el('p','Citation revised or unavailable. Inspect the evidence history before using this statement.','warning'))
    for(const id of f.verified||[]){
      const ev=events.find(e=>e.id===id)
      if(!ev){
        article.append(el('p','The linked passage is unavailable. Reopen the snapshot.','warning'))
        continue
      }
      const quote=el('p')
      quote.append(el('mark',ev.quote))
      const loc=ev.locator
      article.append(quote,el('p','Verified quotation · '+(loc.section||'text')+' ¶'+loc.paragraph+' · page '+loc.page+' · bytes ['+loc.utf8_bytes.join(', ')+')'),
        inspectLink(v.edition,f.verified.length===1?h.title:h.title+' · '+savedPassageLabel(ev),id))
    }
    if(!f.verified?.length)article.append(inspectLink(v.edition,'Inspect source · '+h.title,undefined,{noCitation:true}))
    if(h.link)add('Source link',h.link)
  }else article.append(el('p','No supporting edition linked.'))
  article.append(meta)
  if(v.note)article.append(detail('Private reviewer note',el('p',v.note)))
  if(v.prior)article.append(findingHistory(v))
  if(sameRun&&v.reviewer==='owner'&&(!v.edition||h)){
    const revise=button('Revise interpretation',async()=>{
      const ticket=navigation
      const m=h?(await request('editions/'+encodeURIComponent(h.edition))).edition:undefined
      if(ticket!==navigation||!revise.isConnected||m?.id!==v.edition)return
      editFinding(h,m,v,true)
    })
    article.append(row(revise))
  }
  return article
}

// SPDX-License-Identifier: Apache-2.0
'use strict'

// Save only an ordered note in a new question revision. Provider simulations
// have separate, fixed terms, explicit scope and a different confirmation.
async function sourceOptions(id,preview){
  const ticket=navigation
  const loading=el('p','Checking fields and quota windows in this library…')
  loading.setAttribute('role','status')
  panel('Compare sources',loading)
  const current=()=>ticket===navigation&&$('modal').open&&loading.isConnected
  let view,q
  try{
    ;[view,q]=await Promise.all([request('owner/route-options/'+id),request('searches/'+id)])
    if(view.version!=='source-review/1'||view.revision!==q.revision||q.id!==id||view.external_requests!==0||view.payable_usd!==0)
      throw Error('This source comparison needs a compatible server.')
  }catch(e){
    if(!current())return
    loading.textContent='No source options available. '+e.message
    $('panel').append(button('Retry comparison',()=>sourceOptions(id,preview)),button('Back to expression',()=>preview(id)))
    return
  }
  if(!current())return
  const titleFor=id=>({
    openalex:'OpenAlex',crossref:'Crossref',trdizin:'TR Dizin',arxiv:'arXiv',pubmed:'PubMed',europepmc:'Europe PMC',
    datacite:'DataCite',zenodo:'Zenodo',openaire:'OpenAIRE',hn_search:'Hacker News via Algolia',stack:'Stack Overflow',
    pmc_id:'PMC ID converter',unpaywall:'Unpaywall',tubitak:'TÜBİTAK',mit:'MIT News',trt:'TRT Haber',nasa:'NASA',w3c:'W3C'
  }[id]||id)
  const eligible=view.sources.filter(o=>!o.excluded)
  const byID=new Map(eligible.map(o=>[o.source,o]))
  const excluded=view.sources.filter(o=>o.excluded)
  const suggested=eligible.filter(o=>o.suggested).map(o=>o.source)
  const prior=q.protocol?.compare_sources
  const original=prior===undefined?suggested:prior.split(',').filter(Boolean)
  let order=[...new Set(original.filter(k=>byID.has(k)))]
  const selected=el('ol',undefined,'source-order')
  const summary=el('div',undefined,'cost-summary')
  summary.setAttribute('role','status')
  const picker=el('div')
  const save=button('Save order as new revision',async()=>{
    save.disabled=true
    const {id:previous,revision,created,...values}=q
    const protocol={...values.protocol,compare_sources:order.join(',')}
    try{
      const result=await request('searches',{...values,previous,sources:['local'],protocol})
      if(ticket===navigation&&selected.isConnected)await preview(result.question)
    }finally{save.disabled=false}
  },true)
  const actions=row(save,button('Back to expression',()=>preview(id)))
  panel('Source comparison · revision '+view.revision,
    el('h2','Where could this search miss evidence?'),
    el('p','Offline comparison only. No queries or credentials leave this library. Saving an order creates a private protocol note. It cannot start a search or authorize a source.'),
    ...(original.length!==order.length?[el('p','Some saved choices are no longer eligible. Check the exclusions before saving a new revision.','warning')]:[]),
    ...(eligible.length?[summary,actions,selected,picker]:[el('p','No matching route. Keep searching locally or review the exclusions below.','warning'),button('Back to expression',()=>preview(id))]),
    detail('Excluded sources · '+excluded.length,...excluded.map(o=>el('p',o.source+' · '+o.excluded))),
    detail('How to read the estimates',
      el('p','Each operation is a hypothetical first page. Each forecast assumes one route running alone. Starts share the remaining attempts, decoded bytes and included units. A missing allowance or an unknown price stops work.'),
      el('p','No cache reuse, attachments or automatic continuation. The metadata deadline is '+view.deadline_seconds+' seconds. The installation day resets '+view.reset+'.'),
      el('p','Term and phrase labels replace private text. Numbers restart with each variant. The provider can lose exact punctuation, spelling, field boundaries or dates. Confirm all substitutions and omissions before relying on a result.'),
      el('p','Discussion and news can document a report or reaction. Verify physical effects from the underlying studies.')))
  $('modal').scrollTop=0
  function refresh(focus){
    let calls=0,units=0,bytes=0
    const tight=[]
    selected.replaceChildren()
    for(const [i,key] of order.entries()){
      const o=byID.get(key),w=o.forecast
      const count=o.shapes.length
      calls+=count
      units+=count*o.units_per_request
      bytes+=count*w.response_bytes
      if(w.starts<count)tight.push(key)
      const li=el('li')
      const edit=(label,fn,disabled=false)=>{
        const b=button(label,fn)
        b.setAttribute('aria-label',label+' '+titleFor(key))
        b.disabled=disabled
        return b
      }
      function shift(offset){
        const next=i+offset
        order.splice(i,1)
        order.splice(next,0,key)
        refresh(key)
      }
      const remove=()=>{
        order.splice(i,1)
        refresh(order[Math.min(i,order.length-1)]||'picker')
      }
      const title=el('strong',(i+1)+' · '+titleFor(key))
      title.tabIndex=-1
      title.id='choice-'+key
      const heading=row(title,el('small',o.lane))
      const controls=row(edit('Move up',()=>shift(-1),!i),edit('Move down',()=>shift(1),i===order.length-1),edit('Remove',remove))
      const top=row(heading,controls)
      top.classList.add('between')
      const countText=quantity(count,'initial request')
      const stop=w.stop==='included balance'?'provider balance unverified or insufficient':w.stop
      const availability=w.starts===0?'Blocked · '+stop:w.starts<count?'Partial · '+w.starts+' requests possible · '+stop:'up to '+quantity(w.starts,'request')+' if used alone'
      const facts=[
        el('p',o.host+' · '+o.access+' · '+o.operation+' · '+o.mapper),
        el('p',o.paging+' · '+o.clock+' · '+w.response_bytes+' decoded bytes and '+o.units_per_request+' included units per request'),
        el('p',w.pool+' pool · cap '+w.pool_cap+' · '+w.spacing_ms+' ms spacing · '+w.stop+(w.earliest?' · earliest '+w.earliest:'')),
        el('p',o.condition)
      ]
      for(const v of o.shapes){
        if(v.variant)facts.push(el('small','Variant '+v.variant+' · '+v.language))
        facts.push(el('code',v.structure))
        if(v.field_names)facts.push(el('p','Fields · '+v.field_names.join(', ')))
        if(v.date_basis)facts.push(el('p',v.date_basis))
        if(v.loss)facts.push(el('p',v.loss.join(' · '),'warning'))
      }
      li.append(top,el('p',o.purpose),el('p',countText+' · '+availability,w.starts<count?'warning':'sub'),detail('Mapping and limits for '+titleFor(key),...facts))
      selected.append(li)
    }
    const limits=quantity(calls,'initial request')+' · up to '+bytes.toLocaleString('en-US')+' decoded bytes · '+units+' included units'
    const over=calls>view.attempts_available||bytes>view.bytes_available||units>view.included_units_available
    summary.replaceChildren(el('strong',limits),
      el('p','Shared capacity · '+view.attempts_available+' attempts, '+view.bytes_available.toLocaleString('en-US')+' bytes and a local ceiling of '+view.included_units_available+' remaining units.'),
      ...(over?[el('p','Worst-case cost exceeds shared capacity. Narrow this selection.','warning')]:[]),
      ...(tight.length?[el('p','Some requests would be blocked for '+tight.map(titleFor).join(', ')+'. See the details below.','warning')]:[]),
      ...(view.local_filters?[el('p','Apply locally · '+view.local_filters.join(', '))]:[]))
    const unpicked=eligible.filter(o=>!order.includes(o.source))
    const options=field('Other eligible mappings',unpicked.map(o=>o.source))
    for(const [i,o] of unpicked.entries())options.input.options[i].text=titleFor(o.source)+' · '+o.purpose
    const add=keys=>{
      const more=keys.filter(k=>byID.has(k)&&!order.includes(k))
      order.push(...more)
      refresh(more[0]||'picker')
    }
    picker.replaceChildren()
    if(unpicked.length){
      const addOne=button('Add source',()=>add([options.value]))
      picker.append(options.label,addOne)
      const presets=row()
      for(const [label,ids] of [['Health',['pubmed','europepmc']],['Computing',['arxiv','stack']],['Research data',['datacite','zenodo']]]){
        if(ids.some(id=>unpicked.some(o=>o.source===id)))presets.append(button('Add '+label,()=>add(ids)))
      }
      if(presets.children.length)picker.append(presets)
    }
    picker.append(button('Reset to suggestions',()=>{order=[...suggested];refresh(order[0]||'picker')}))
    if(focus==='picker')picker.querySelector('select,button')?.focus()
    else if(focus)$('choice-'+focus)?.focus()
  }
  refresh()
}

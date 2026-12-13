// SPDX-License-Identifier: Apache-2.0
'use strict'

// Suggestions are authored prompts. No suggested text enters the query until
// the researcher accepts it. Neither this editor nor its preview has a route
// to a provider.
function createStrategyEditor(){
  const glossary='en-tr/1'
  const pairs=[
    ['Field experiment','shade','gölge'],
    ['Field experiment','shading','gölgeleme'],
    ['Crop measurement','canopy temperature','bitki örtüsü sıcaklığı'],
    ['Crop measurement','leaf temperature','yaprak sıcaklığı'],
    ['Soil measurement','soil moisture','toprak nemi'],
    ['Urban climate','urban heat island','kentsel ısı adası'],
    ['Urban climate','heat island','ısı adası'],
    ['Edge computing','edge device','uç cihaz'],
    ['Edge computing','inference latency','çıkarım gecikmesi'],
    ['Data transfer','round trip time','gidiş dönüş süresi'],
    ['Model evaluation','mean absolute error','ortalama mutlak hata']
  ]
  const notes=['population','intervention','outcome','evidence','setting','uncertainty','include','exclude']
  const restrictions={language:'record-language',focus:'focus',source:'source',author:'author',subject:'subject',date_basis:'date-basis',undated:'undated'}
  const lines=s=>s.split(/\r?\n/).map(v=>v.trim()).filter(Boolean)
  const toGroups=s=>lines(s).map(line=>line.split('|').map(v=>v.trim()))
  const fromGroups=groups=>(groups||[]).map(g=>g.join(' | ')).join('\n')
  const extras=[]
  const primary={query:$('query'),language:$('language'),field:$('field'),groups:$('concepts'),omit:$('omit')}
  let sources={},busy=false
  const message=s=>{$('edit-status').textContent=s}
  function mode(){
    const m=$('method').value
    $('ranked').hidden=m!=='ranked'
    const text={ranked:'Check translated terms before saving. No terms leave this library.',
      any:'Plain words are alternatives. Double quotes keep a phrase together.',
      literal:'Literal mode matches the exact text, including case and punctuation.',
      identifier:'Enter an edition ID, source:record or DOI. No translation or term expansion is applied.'}
    $('matching-hint').textContent=text[m]||''
  }
  function readVariant(x){
    const concepts=toGroups(x.groups.value)
    if(concepts.some(group=>group.some(t=>!t)))throw Error('Fill all terms between | separators.')
    if(!concepts.length&&!x.query.value.trim())throw Error('Give each variant terms or concepts, or remove it.')
    return {query:x.query.value,language:x.language.value,field:x.field.value,concepts,exclude:lines(x.omit.value)}
  }
  function collect(){
    const query=$('query').value
    const q={query,original:$('original').value||query,turkish:$('turkish').value,language:$('language').value,
      mode:$('method').value,sources:['local'],from:$('from').value.trim(),to:$('to').value.trim(),protocol:{}}
    if(question)q.previous=question.id
    for(const name of notes)if($(name).value)q.protocol[name]=$(name).value
    const filters={}
    for(const [k,id] of Object.entries(restrictions))if($(id).value)filters[k]=$(id).value
    const kinds=$('kinds').value.split(',').map(v=>v.trim()).filter(Boolean)
    if(kinds.length)filters.kinds=kinds
    if(Object.keys(filters).length)q.filters=filters
    if(q.mode==='ranked'){
      q.variants=[primary,...extras].map(readVariant)
      const meta=v=>['author','subject'].includes(v.field)
      if(q.variants.some(x=>meta(x)!==meta(q.variants[0])))
        throw Error('Choose only author and subject fields in one search, or search text and apply the CSL filters.')
      Object.assign(q.protocol,sources)
    }
    return q
  }
  function loadVariant(x,v){
    x.field.value=v.field||''
    x.language.value=v.language||'en'
    x.groups.value=fromGroups(v.concepts)
    x.omit.value=(v.exclude||[]).join('\n')
    x.query.value=v.query||''
  }
  function updateNumbers(){
    extras.forEach((x,i)=>{x.title.textContent='Alternative '+(i+2)})
    more.disabled=extras.length>=3
  }
  function alternative(v,focus){
    if(extras.length===3)throw Error('Use up to four variants. Remove an alternative to add another.')
    const box=el('fieldset'),title=el('legend')
    const fields=el('div',undefined,'fields')
    const x={title}
    const input=(key,name,id)=>{
      const label=el('label',name)
      const n=$(id).cloneNode(true)
      n.removeAttribute('id')
      n.removeAttribute('aria-label')
      n.removeAttribute('placeholder')
      n.required=false
      label.append(n)
      fields.append(label)
      x[key]=n
    }
    input('language','Variant language','language')
    input('field','Variant field','field')
    input('query','Variant terms','query')
    input('groups','Variant concepts','concepts')
    input('omit','Omit from this variant','omit')
    loadVariant(x,v)
    box.append(title,fields,button('Remove variant',()=>{
      extras.splice(extras.indexOf(x),1)
      box.remove()
      updateNumbers()
      more.focus()
    }))
    $('variants').append(box)
    extras.push(x)
    updateNumbers()
    if(focus)x.query.focus()
  }
  const more=button('Add variant',()=>alternative({language:primary.language.value==='en'?'tr':'en',field:primary.field.value},true))
  $('more-variants').append(more)
  function open(q={}){
    $('search').reset()
    $('variants').replaceChildren()
    extras.length=0
    sources={}
    for(const k of ['glossary','keyword_source','ascii'])if(q.protocol?.[k])sources[k]=q.protocol[k]
    for(const name of notes)$(name).value=q.protocol?.[name]||''
    for(const id of ['original','turkish','from','to'])$(id).value=q[id]||''
    $('method').value=q.mode||'ranked'
    for(const [k,id] of Object.entries(restrictions))$(id).value=q.filters?.[k]||''
    $('kinds').value=(q.filters?.kinds||[]).join(', ')
    const variants=q.variants||[]
    loadVariant(primary,{language:q.language,...variants[0],query:variants[0]?.query||q.query})
    for(const v of variants.slice(1))alternative(v)
    updateNumbers()
    savedPreview.hidden=!q.id
    message('')
    mode()
  }

  // Adding a group to an empty editor would silently replace the user's
  // free-form terms. Offer alternatives instead, unless a group exists.
  function suggest(terms,origin,value){
    const valid=terms.filter(t=>t.length<=256&&!/[|\r\n]/.test(t))
    if(!valid.length)return el('p','No eligible terms.')
    const text=valid.join(' | ')
    const buttons=row()
    const record=()=>{
      if(origin==='keyword_source'){
        const keys=new Set((sources[origin]||'').split(' ').filter(Boolean))
        keys.add(value)
        sources[origin]=Array.from(keys).join(' ')
      }else sources[origin]=value
      $('modal').close()
      message('Added '+text+'. Review this change before saving.')
    }
    const groups=toGroups(primary.groups.value)
    if(groups.length){
      groups.forEach((g,i)=>buttons.append(button('Add to group '+(i+1),()=>{
        groups[i]=[...new Set([...g,...valid])]
        primary.groups.value=fromGroups(groups)
        record()
        primary.groups.focus()
      })))
      buttons.append(button('Require new group',()=>{
        primary.groups.value=fromGroups([...groups,valid])
        record()
        primary.groups.focus()
      }))
    }else{
      buttons.append(button('Start groups with these terms',()=>{
        primary.groups.value=text
        record()
        primary.groups.focus()
      }))
    }
    return buttons
  }
  function reviewGlossary(){
    panel('Bilingual glossary',el('p',glossary+' · Check the domain and spell out ambiguous abbreviations. The first concept group overrides the search bar.'))
    for(const [domain,en,tr] of pairs){
      const group=detail(domain+' · '+en+' / '+tr,
        el('p','Add these as alternatives in the primary group, or create a separate language variant.'),
        suggest([en,tr],'glossary',glossary))
      for(const [lang,term] of [['en',en],['tr',tr]])group.append(button('Add '+lang.toUpperCase()+' variant',()=>{
        alternative({language:lang,query:'"'+term+'"',field:primary.field.value})
        sources.glossary=glossary
        $('modal').close()
        extras.at(-1).query.focus()
        message('Review the added '+lang.toUpperCase()+' phrase before saving.')
      }))
      $('panel').append(group)
    }
  }
  function reviewASCII(){
    const strip=s=>s.normalize('NFD').replace(/\p{M}/gu,'').replaceAll('ı','i')
    const groups=toGroups(primary.groups.value)
    const candidates=groups.length?groups.flat():[primary.query.value]
    panel('ASCII alternatives',el('p','Spelling changes can merge unrelated words. The original text stays in place. Inspect each suggested spelling.'))
    let count=0
    for(const s of new Set(candidates)){
      const t=strip(s)
      if(t===s||/[^\x20-\x7e]/.test(t))continue
      count++
      $('panel').append(el('h3',s+' → '+t))
      if(groups.length)$('panel').append(suggest([t],'ascii','latin/1'))
      else $('panel').append(button('Add spelling variant',()=>{
        alternative({language:'en',field:primary.field.value,query:t,exclude:lines(primary.omit.value)})
        sources.ascii='latin/1'
        $('modal').close()
        extras.at(-1).query.focus()
      }))
    }
    if(count===0)$('panel').append(el('p','No alternate Latin spelling in the primary terms.'))
  }
  async function keywords(){
    if(!selected)throw Error('Select a result with permitted CSL keywords first.')
    const edition=selected
    const result=await request('editions/'+edition)
    if(selected!==edition)return
    panel('Selected edition keywords',el('h3',result.edition.title),el('p',edition+' · Only add terms you may retain in the protocol. The first group overrides the search bar.'))
    const values=[...new Set(result.subjects||[])].filter(s=>s.length<=256&&!/[|\r\n]/.test(s))
    if(values.length===0)$('panel').append(el('p','This edition has no eligible indexed CSL keywords.'))
    for(const s of values.slice(0,32))$('panel').append(el('h3',s),suggest([s],'keyword_source',edition))
    if(values.length>32)$('panel').append(el('p','Showing 32 of '+values.length+' eligible terms.'))
  }
  $('suggestions').append(button('Review glossary',reviewGlossary),button('Review ASCII spellings',reviewASCII),button('Review selected keywords',keywords))
  async function execute(id,plan,revision){
    if(busy)return
    const ticket=navigation
    busy=true
    try{
      const result=await request('searches/'+id+'/runs',{mode:'local',plan,revision})
      const q=await request('searches/'+id)
      if(ticket!==navigation)return
      $('modal').close()
      await openQuestion(q,result.run)
      $('protocol').open=false
    }finally{busy=false}
  }
  async function preview(id){
    const ticket=navigation
    const p=await request('searches/'+id+'/preview',{})
    if(ticket!==navigation)return
    panel('Local search · revision '+p.revision,el('p','Saved in this library · 0 external requests'),
      el('h3','Exact match expression'),el('pre',p.expression),el('p',p.recipe),
      el('h3','Matching limits'),el('pre',JSON.stringify({...p.filters,from:p.from,through:p.to},null,2)),
      detail('Saved strategy digest',el('code',p.plan)),
      row(button('Search this revision',()=>execute(id,p.plan,p.revision),true),button('Compare sources',()=>sourceOptions(id,preview))))
    $('modal').scrollTop=0
  }
  async function save(look){
    if(busy||!$('search').reportValidity())return
    const ticket=navigation
    busy=true
    const snapshot=()=>['submit','preview-local'].forEach(id=>$(id).disabled=busy)
    snapshot()
    message('Saving this revision…')
    let saved
    try{
      const q=collect()
      saved=await request('searches',q)
    }catch(e){
      const reason=e.status===400?'Check date order, double quotes and the limit of 32 terms.':e.message
      message(reason)
      throw Error(reason)
    }finally{
      busy=false
      snapshot()
    }
    if(ticket!==navigation)return
    message('Revision '+saved.revision+' saved in Library.')
    if(look)return preview(saved.question)
    return execute(saved.question,undefined,saved.revision)
  }
  const savePreview=button('Save and preview',()=>save(true))
  savePreview.id='preview-local'
  const savedPreview=button('View saved expression',()=>preview(question.id))
  $('strategy-actions').append(savePreview,savedPreview)
  $('method').onchange=mode
  $('search').onsubmit=act(()=>save(false))
  open()
  return {open}
}

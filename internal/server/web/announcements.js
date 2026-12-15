// SPDX-License-Identifier: Apache-2.0
'use strict'

function savedAnnouncement(out,m){
  const post=m.announcement
  if(!post)return
  const card=el('section',undefined,'copy-review')
  card.append(el('h3','Manual announcement link'),el('p',m.rights.attribution),el('code',m.link),
    el('p','Post date · '+(m.date||'unknown')),
    el('p','Event · '+(post.event_start||'unknown')+(post.event_end?' through '+post.event_end:'')),
    el('p','First recorded · '+m.retrieved_at))
  if(post.report_doi)card.append(el('p','Announced paper · separate unverified DOI'),el('code',post.report_doi),
    el('p','Review the paper independently before adding a reports-on link.'))
  card.append(el('p','The label and dates were entered locally. No post was fetched.'))
  out.append(card)
}

function announcementForm(){
  const source=field('Publication',['neurips','research_blog'])
  source.input.options[0].textContent='NeurIPS Blog'
  source.input.options[1].textContent='Google Research Blog'
  const link=field('Post permalink')
  link.input.autocomplete='off'
  link.input.spellcheck=false
  const label=field('Your own short label'),lang=field('Post language',['und','en','tr'])
  lang.input.options[0].textContent='Unknown'
  const date=name=>{
    const f=field(name)
    f.input.type='date'
    return f
  }
  const published=date('Original post date'),from=date('Event start'),through=date('Event end')
  const paper=field('Announced paper DOI (optional)'),basis=field('Permission basis for this link')
  const until=date('First day without permission (UTC)')
  const check=name=>{
    const f=field(name)
    f.input.type='checkbox'
    return f
  }
  const permit=check('I may retain and display this permalink locally.')
  const own=check('These are my own annotations. I entered no text from the post.')
  const index=check('I permit local indexing of my label.')
  const help=el('p')
  const hint=()=>help.textContent=source.value==='neurips'?'Expected path on blog.neurips.cc · /YYYY/MM/DD/post-name/':'Expected path on research.google · /blog/post-name/'
  source.input.onchange=hint
  hint()
  const active=node=>node.isConnected&&$('modal').open
  const form=()=>{
    panel('Add an announcement',el('h2','Save a private link'),
      el('p','Use a public HTTPS post link without tracking, query or fragment. No page is fetched. Leave uncertain dates blank.'),
      source.label,link.label,help,label.label,lang.label,published.label,from.label,through.label,paper.label,basis.label,until.label,permit.label,own.label,index.label,preview)
    source.input.focus()
  }
  const preview=button('Review local link',async()=>{
    if(!permit.input.checked||!own.input.checked||!index.input.checked||!link.value.trim()||!label.value.trim()||!basis.value.trim())
      throw Error('Check the permalink, label, permission and all three local choices.')
    if([published,from,through,until].some(f=>!f.input.validity.valid))throw Error('Check the dates.')
    const entry={source:source.value,url:link.value.trim(),label:label.value.trim(),language:lang.value,published:published.value,event_start:from.value,
      event_end:through.value,report_doi:paper.value.trim(),basis:basis.value.trim(),until:until.value?until.value+'T00:00:00Z':'',permit_link:true,own_annotations:true,index:true}
    preview.disabled=true
    let review
    try{
      review=await request('announcements',{entry})
    }catch(e){
      if(!active(preview))return
      if(e.status===403)throw Error('Link intake blocked. Check the local option, provider switch, profile and permission dates.')
      if(e.status===422)throw Error('Check the post path, date order, plain label and DOI. Use a post permalink and a bare DOI only.')
      throw e
    }finally{preview.disabled=false}
    if(!active(preview))return
    const back=button('Edit annotation',form)
    const save=button('Save local link',async()=>{
      back.disabled=save.disabled=true
      try{
        const added=await request('announcements',{entry,confirm:review.digest})
        if(!active(save))return
        await dismissPanel()
        if(production){await shelf();return}
        $('message').textContent='Saved local annotation · '+added.edition+'. Search your label or refresh a local question.'
        $('query').focus()
      }catch(e){
        if(!active(save))return
        back.disabled=false
        back.focus()
        throw e
      }
    },true)
    const title=el('h2',entry.label)
    title.tabIndex=-1
    panel('Review local link',title,el('p',source.input.selectedOptions[0].textContent+' · '+entry.language),
      el('code',entry.url),el('p','Post date · '+(entry.published||'unknown')),
      el('p','Event · '+(entry.event_start||'unknown')+(entry.event_end?' through '+entry.event_end:'')),
      el('p','Announced paper · '+(entry.report_doi||'none supplied')),
      el('p','Permission · '+entry.basis+(entry.until?' · expires '+entry.until:'')),
      el('p','Local link and annotations only. No provider request, post contents, reviewer grant or redistribution.'),row(save,back))
    title.focus()
  },true)
  form()
}

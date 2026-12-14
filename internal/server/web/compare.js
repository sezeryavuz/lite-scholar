// SPDX-License-Identifier: Apache-2.0
'use strict'

// Show only observed words. No locale folding, numeric conversion or
// reassignment of a saved locator. Keep a sign with its measurement.
function compareWords(left,right) {
  const split=s=>s.match(/[+−-]?\p{N}+(?:[,.]\p{N}+)*|[\p{L}\p{M}]+|\s+|[^\s]/gu)||[]
  const a=split(left),b=split(right)
  const matched=[new Set(),new Set()]
  const pair=(i,j)=>{matched[0].add(i);matched[1].add(j)}
  const coarse=(a.length+1)*(b.length+1)>262144
  if(coarse){
    let i=0,x=a.length-1,y=b.length-1
    while(i<=x&&i<=y&&a[i]===b[i]){pair(i,i);i++}
    while(x>=i&&y>=i&&a[x]===b[y])pair(x--,y--)
  }else{
    const width=b.length+1
    const lengths=new Uint16Array((a.length+1)*width)
    for(let i=a.length-1;i>=0;i--)for(let j=b.length-1;j>=0;j--){
      const k=i*width+j
      lengths[k]=a[i]===b[j]?1+lengths[k+width+1]:Math.max(lengths[k+1],lengths[k+width])
    }
    let i=0,j=0
    while(i<a.length&&j<b.length){
      const k=i*width+j
      if(a[i]===b[j])pair(i++,j++)
      else if(lengths[k+width]>=lengths[k+1])i++
      else j++
    }
  }
  const group=(xs,side)=>{
    const parts=[]
    for(const [i,word] of xs.entries()){
      const changed=!matched[side].has(i)
      if(parts.at(-1)?.changed===changed)parts.at(-1).text+=word
      else parts.push({changed,text:word})
    }
    return parts
  }
  return {coarse,parts:[group(a,0),group(b,1)]}
}

async function comparePassages(base) {
  const ticket=navigation
  const id=run.id
  const holder=el('div')
  const alive=()=>ticket===navigation&&holder.isConnected&&$('modal').open
  const back=button('Back to changes',()=>changes(base))
  panel('Passage comparison',holder,back)
  holder.append(el('p','Reading permitted editions from both snapshots…'))
  const leftRun=await request('runs/'+base+'?limit=100')
  if(!alive())return
  holder.replaceChildren(el('h2','What changed in the text?'),
    el('p','Choose two editions. Each passage is read independently. A wording match cannot confirm that the methods, populations or units agree.'))
  const earlier=leftRun.hits||[]
  const output=el('div')
  output.setAttribute('aria-live','polite')
  const controls=el('div',undefined,'comparison')
  const options=detail('Choose sections or exact byte ranges')
  let version=0
  const erase=()=>{version++;output.replaceChildren()}
  const encoder=new TextEncoder()
  const build=(label,snapshot,list)=>{
    const slot=el('div')
    const source=field(label+' edition',[])
    source.input.add(new Option('Select an edition with text',''))
    const add=rows=>{
      for(const x of rows)if(x.sha256)source.input.add(new Option(x.title+' · '+x.edition,x.edition))
    }
    add(list)
    slot.append(source.label)
    const section=field(label+' section')
    const start=field(label+' start byte'),end=field(label+' end byte')
    for(const value of [start,end]){value.input.inputMode='numeric';value.input.placeholder='Optional'}
    section.input.placeholder='Exact heading'
    if(snapshot.mode==='example')section.input.value='Results'
    const range=el('div')
    range.append(section.label,row(start.label,end.label))
    const selected=()=>list.find(h=>h.edition===source.value)
    for(const f of [start,end,section])f.input.oninput=erase
    source.input.onchange=()=>{start.input.value=end.input.value='';section.input.value='';erase()}
    const prepare=()=>{
      const item=selected()
      if(!item)throw Error('Select two editions with accessible text.')
      const params=new URLSearchParams()
      if(section.value)params.set('section',section.value)
      if(start.value||end.value){
        if(!/^\d+$/.test(start.value)||!/^\d+$/.test(end.value)||Number(end.value)<=Number(start.value)||Number(end.value)-Number(start.value)>2048)
          throw Error(label+' needs a start and an exclusive end, up to 2,048 UTF-8 bytes apart.')
        params.set('start',start.value)
        params.set('end',end.value)
      }
      return {label,snapshot,item,params}
    }
    return {slot,add,range,source,prepare}
  }
  const a=build('Baseline',leftRun,earlier)
  const b=build('Current',run,hits)
  controls.append(a.slot,b.slot)
  let cursor=leftRun.next_cursor
  if(cursor){
    const more=button('Load more baseline records',async()=>{
      more.disabled=true
      try {
        const page=await request('runs/'+base+'/hits?limit=100&cursor='+encodeURIComponent(cursor))
        if(!alive())return
        const batch=page.hits||[]
        earlier.push(...batch)
        a.add(batch)
        cursor=page.next_cursor
        if(!cursor)more.remove()
      }finally{more.disabled=false}
    })
    a.slot.append(more)
  }
  const fields=el('div',undefined,'comparison')
  fields.append(a.range,b.range)
  options.append(fields,el('p','Leave both offsets empty to read the first line after the heading. Without a heading, selection begins at the start of the text.'))
  const next=hits.find(h=>h.sha256&&earlier.some(x=>x.sha256&&h.edition!==x.edition&&h.family&&h.family===x.family))
  if(next){
    a.source.input.value=earlier.find(x=>x.sha256&&x.edition!==next.edition&&x.family===next.family).edition
    b.source.input.value=next.edition
  }
  const read=async side=>{
    const {item,params}=side
    const route='editions/'+item.edition
    const p=await request(route+'/passages?'+params)
    if(!p.quote||!p.locator)throw Error('Passage unavailable.')
    const [begin,end]=p.locator.utf8_bytes
    const raw=encoder.encode(p.quote)
    const digest=[...new Uint8Array(await crypto.subtle.digest('SHA-256',raw))].map(x=>x.toString(16).padStart(2,'0')).join('')
    if(p.edition!==item.edition||p.sha256!==item.sha256||p.quote_sha256!==digest||!Number.isSafeInteger(begin)||!Number.isSafeInteger(end)||begin<0||end-begin!==raw.length||raw.length>2048||
       (params.has('start')&&(begin!==Number(params.get('start'))||end!==Number(params.get('end')))))
      throw Error('The stored edition, range or quotation digest changed.')
    return p
  }
  const inspectSide=async (side,p)=>{
    const {item,snapshot}=side
    const q=await request('searches/'+snapshot.question)
    if(!alive())return
    $('modal').close()
    const params=new URLSearchParams({section:p.locator.section||'',start:p.locator.utf8_bytes[0],end:p.locator.utf8_bytes[1]})
    await openQuestion(q,snapshot.id,{edition:item.edition,params,hash:p.sha256,quote:p.quote_sha256})
  }
  const card=(side,p,meta,spans)=>{
    const section=el('section',undefined,'difference')
    const words=el('blockquote')
    let offset=p.locator.utf8_bytes[0]
    const altered=[]
    for(const part of spans){
      const end=offset+encoder.encode(part.text).length
      if(part.changed){
        const mark=el('mark',part.text)
        mark.title='Changed bytes ['+offset+', '+end+')'
        words.append(mark)
        altered.push('['+offset+', '+end+')')
      }else words.append(document.createTextNode(part.text))
      offset=end
    }
    const l=p.locator
    section.append(el('small',side.label+' · Edition '+(meta.edition.version||'unknown')),
      el('h3',side.item.title),row(el('span','Notice status','sub'),el('span',meta.warning,meta.warning==='unchecked'?'sub':'warning')),words,
      el('p',[(l.section||'Text')+' ¶'+l.paragraph,'page '+l.page,'bytes ['+l.utf8_bytes.join(', ')+')'].join(' · '),'sub'),
      el('p',altered.length?'Changed bytes '+altered.join(', '):'No changed words on this side.'),
      detail('Check source and hashes',el('p',side.item.source+' · '+p.edition),el('p','Text'),el('code',p.sha256),
        el('p','Quotation'),el('code',p.quote_sha256),...(meta.edition.original?[el('p','File'),el('code',meta.edition.original)]:[])),
      button('Inspect '+side.label.toLowerCase(),()=>inspectSide(side,p)))
    return section
  }
  const compare=button('Compare selected passages',async()=>{
    erase()
    const seq=version
    const sides=[a.prepare(),b.prepare()]
    if(sides[0].item.edition===sides[1].item.edition)throw Error('Choose different editions. No citation has moved.')
    compare.disabled=true
    output.append(el('p','Checking both passages…'))
    try{
      const passages=await Promise.all(sides.map(read))
      if(!alive()||version!==seq)return
      const meta=await Promise.all(sides.map(x=>request('editions/'+x.item.edition)))
      if(!alive()||version!==seq)return
      for(const [i,value] of meta.entries())if(value.edition.id!==passages[i].edition||value.edition.sha256!==passages[i].sha256||value.warning!==passages[i].warning)
        throw Error('Access, version or notice changed while reading.')
      const [left,right]=passages
      const diff=compareWords(left.quote,right.quote)
      const grid=el('div',undefined,'comparison')
      for(const [i,side] of sides.entries())grid.append(card(side,passages[i],meta[i],diff.parts[i]))
      const verdict=left.quote===right.quote?'Identical selected bytes':diff.coarse?'Changed block · long passages':'Changed wording'
      const status=el('h3',verdict)
      const caveat=el('p','Citations stay with their original editions. Inspect each source before saving a new quotation.')
      if(meta.some(m=>m.edition.media==='application/pdf'))caveat.append(' For PDF text, compare the rendered pages, including table notes.')
      output.replaceChildren(status,grid,caveat)
      status.tabIndex=-1
      status.focus({preventScroll:true})
    }catch(e){
      if(!alive()||seq!==version)return
      output.replaceChildren(el('p','Both passages withheld. Check permissions, headings and byte ranges.','warning'))
      throw e
    }finally{compare.disabled=false}
  },true)
  holder.append(controls,options,row(compare,back),output)
  if(!earlier.some(h=>h.sha256)||!hits.some(h=>h.sha256))output.append(el('p','Both snapshots need an accessible text edition. Check the baseline pages or choose another snapshot.'))
  else if(next)output.append(el('p','Suggested pair from one saved work family. Confirm the two selections before reading.'))
  $('modal').scrollTop=0
  a.source.input.focus({preventScroll:true})
}

// SPDX-License-Identifier: Apache-2.0
'use strict'

// This path starts only when the researcher asks for a bibliography.
// A plain JSON or read-only export remains a separate choice.
function bibliographyOptions(snapshot,revision,back){
  const formats={'BibTeX':'bibtex','RIS':'ris','CSL-JSON':'csl'}
  const format=field('Bibliography format',Object.keys(formats))
  const who=field('Archive audience',['Private local study','Redacted handoff'])
  const status=el('p')
  status.setAttribute('role','status')
  const preview=button('Preview ZIP',async()=>{
    const audience=who.input.selectedIndex===0?'local':'share'
    const kind=formats[format.value]
    const label=format.value
    preview.disabled=who.input.disabled=format.input.disabled=true
    status.textContent='Checking editions and comparing fields…'
    try{
      const item=await request('exports',{run:snapshot,revision,audience,format:kind})
      if(!preview.isConnected||!$('modal').open)return
      const b=item.bibliography
      if(!b||b.format!==kind||item.request?.run!==snapshot||item.request.revision!==revision||
          item.request.audience!==audience||!Array.isArray(b.losses)||b.losses.some(v=>typeof v!=='string')||!Number.isSafeInteger(b.count)||
          b.count<1||typeof b.coverage_complete!=='boolean'||!Number.isSafeInteger(b.archive_bytes)||
          b.archive_bytes<1||b.archive_bytes>16*1024*1024||!/^export_[a-f0-9-]+$/.test(item.id)||
          ![item.digest,b.file_sha256,b.export_sha256,b.sidecar_sha256].every(v=>typeof v==='string'&&/^[0-9a-f]{64}$/.test(v))){
        throw Error('The preview is incomplete or incompatible. No archive was approved.')
      }
      showBibliography(item,label,back)
    }catch(error){
      if(!preview.isConnected||!$('modal').open)return
      if(error.status===507)throw Error('This ZIP exceeds the available space or memory limit. Stream the evidence JSON instead and convert it offline.')
      if(error.status===422)throw Error('A bibliography needs at least one permitted record and distinct citation keys. Inspect the JSON and check dates, identifiers and links.')
      throw error
    }finally{
      preview.disabled=who.input.disabled=format.input.disabled=false
      status.textContent=''
    }
  })
  const box=el('section',undefined,'bib-options')
  box.append(el('h3','Include a bibliography'),
    el('p','Save one ZIP with the evidence, references, a JSON sidecar and checksums. Review field changes first.'),
    row(format.label,who.label),row(preview,status))
  return box
}

// Collapse repeated messages without dropping a record number.
function bibliographyChanges(losses){
  const groups=new Map(),whole=[]
  for(const text of losses){
    const match=text.match(/^([1-9][0-9]*) · (.+)$/)
    if(!match){whole.push(text);continue}
    const [,position,description]=match
    if(!groups.has(description))groups.set(description,[])
    groups.get(description).push(Number(position))
  }
  const lines=[...whole]
  for(const [message,numbers] of groups){
    const ranges=[]
    for(let i=0;i<numbers.length;i++){
      const first=numbers[i]
      while(i+1<numbers.length&&numbers[i+1]===numbers[i]+1)i++
      ranges.push(first===numbers[i]?String(first):first+'–'+numbers[i])
    }
    lines.push((numbers.length===1?'Record ':'Records ')+ranges.join(', ')+' · '+message)
  }
  return lines
}

function showBibliography(item,label,back){
  const b=item.bibliography
  const local=item.request.audience==='local'
  const title=el('h2',local?'Private study':'Redacted handoff')
  title.append(el('span',label,'bib-format'))
  title.tabIndex=-1
  const list=el('div',undefined,'bib-changes')
  list.tabIndex=0
  list.setAttribute('role','region')
  list.setAttribute('aria-label','Field changes by record number')
  list.textContent=bibliographyChanges(b.losses).join('\n\n')
  const omissions=el('div')
  if(item.omissions?.length){
    const ul=el('ul',undefined,'bib-omissions')
    const counts=new Map()
    for(const text of item.omissions)counts.set(text,(counts.get(text)||0)+1)
    for(const [text,count] of counts){
      ul.append(el('li',text+(count>1?' × '+count:'')))
    }
    omissions.append(el('strong','Excluded from evidence'),ul)
  }
  const check=field('I reviewed the omissions and field changes.')
  check.input.type='checkbox'
  check.label.className='bib-check'
  check.label.prepend(check.input)
  const message=el('p')
  message.setAttribute('role','status')
  const here=()=>save.isConnected&&$('modal').open
  const save=button('Confirm and save ZIP',async()=>{
    if(!check.input.checked||save.disabled)return
    save.disabled=check.input.disabled=true
    message.textContent='Rechecking permissions and file hashes…'
    try{
      const path='exports/'+item.id
      const result=await request(path+'/confirm',{digest:item.digest})
      if(!here())return
      if(result.confirmed!==true||result.id!==item.id||result.digest!==item.digest){
        throw Error('Confirmation mismatch. No file saved.')
      }
      const response=await fetch('/v1/'+path,{cache:'no-store',redirect:'error',headers:{Accept:'application/zip'}})
      if(!here())return
      if(!response.ok||response.headers.get('content-type')!=='application/zip'||
          Number(response.headers.get('content-length'))!==b.archive_bytes){
        throw Error('Download unavailable. Check access and open a fresh preview.')
      }
      const data=await response.arrayBuffer()
      const digest=[...new Uint8Array(await crypto.subtle.digest('SHA-256',data))].map(n=>n.toString(16).padStart(2,'0')).join('')
      if(!here())return
      if(data.byteLength!==b.archive_bytes||digest!==item.digest){
        throw Error('Archive integrity check failed. No file saved.')
      }
      const a=el('a')
      const url=URL.createObjectURL(new Blob([data],{type:'application/zip'}))
      a.href=url
      a.download='study.zip'
      a.click()
      setTimeout(()=>URL.revokeObjectURL(url),30000)
      message.textContent='ZIP verified. Keep the archive digest separately.'
    }catch(error){
      if(!here())return
      message.textContent=''
      check.input.disabled=check.input.checked=false
      throw error
    }
  },true)
  save.classList.add('bib-save')
  save.disabled=true
  check.input.onchange=()=>{save.disabled=!check.input.checked}
  panel('Bibliography preview',title,
    el('p',quantity(b.count,'record')+' · review revision '+item.request.revision+' · '+Math.ceil(b.archive_bytes/1024)+' KiB'),
    el('p',b.coverage_complete?'The recorded run reports complete coverage.':'Partial coverage. See the gaps in evidence.json.',b.coverage_complete?'':'warning'),
    el('p',local?'Includes private strategy and reviewer notes. Keep every member private.':'Check redistribution rights and attribution before sharing any member.'),
    omissions,el('h3','Bibliography changes'),
    el('p','Numbers follow the evidence file. Keep the sidecar in case your citation tool drops fields.'),
    list,
    detail('Inspect SHA-256 digests',el('p','Complete ZIP'),el('code',item.digest),el('p','Evidence'),el('code',b.export_sha256),
      el('p',label),el('code',b.file_sha256),el('p','JSON sidecar'),el('code',b.sidecar_sha256)),
    check.label,row(save,button('Change options',back)),message)
  title.focus()
  $('modal').scrollTop=0
}

// SPDX-License-Identifier: Apache-2.0
'use strict'

// A selected file has a separate review, identity and rights statement.
// Never use the filename or source record as a bibliographic default.
function attachmentDetails(out,m){
  if(m.attached_to){
    const source=hits.find(v=>v.edition===m.attached_to)
    if(source)out.append(button('Return to source record',async()=>{
      filterLane('all')
      await inspect(source,true)
      if(selected===source.edition)$('reader').focus()
    }))
  }
  out.append(button('Local files',()=>localFiles(m)))
}

function attachmentCoverage(snapshot,host){
  if(snapshot.mode!=='attachment')return
  host.append(el('p',snapshot.attachment?
    'A local file was selected for comparison. Earlier results and gaps are preserved. Review the file separately before linking studies or citing it.':
    'File comparison incomplete. Check current permissions.'))
  if(snapshot.base)host.append(button('Back to earlier snapshot',async()=>{
    await openQuestion(question,snapshot.base)
    const parent=hits.find(h=>h.edition===snapshot.copy_from)
    if(run?.id===snapshot.base&&parent&&selected!==parent.edition)await inspect(parent,true)
    if(run?.id===snapshot.base)$('reader').focus()
  }))
}

async function localFiles(m,cursor='',saved=''){
  const section=el('section')
  const heading=el('h2',m.title)
  const progress=el('p','Reading local files…')
  progress.setAttribute('role','status')
  heading.tabIndex=-1
  section.append(heading,el('p','Source record · '+m.id+' · edition '+m.version),progress)
  panel('Local files',section)
  heading.focus()
  const ticket=inspection
  const active=()=>ticket===inspection&&section.isConnected&&$('modal').open
  const reload=button('Reload files',()=>localFiles(m))
  let listing
  try{
    listing=await request('editions/'+m.id+'/artifacts'+(cursor?'?cursor='+encodeURIComponent(cursor):''))
  }catch(error){
    if(!active())return
    progress.textContent='Unable to list files for this record.'
    section.append(reload)
    throw error
  }
  if(!active())return
  if(listing.parent!==m.id||!Array.isArray(listing.items))throw Error('Unexpected file list. Check the API version.')
  progress.textContent='Current source status · '+listing.warning
  if(listing.warning!=='unchecked')progress.className='warning'
  if(saved)section.append(el('p','Saved edition · '+saved+'. The earlier snapshot is unchanged.'))
  section.append(el('p','Compare the title, authors, version and permission. Each selection opens a separate snapshot unless this file is already present.'),
    row(button('Attach a local file',()=>attachmentForm(m),true),reload))
  if(!listing.items.length)section.append(el('p',listing.next_cursor||cursor?'No accessible files on this page.':'No accessible local files attached.'))
  const pick=async file=>{
    if(!active())return
    const present=hits.find(h=>h.edition===file.edition)
    const dialog=$('modal')
    if(present){
      if(present.sha256!==file.sha256)throw Error('Contents changed. Reload the snapshot.')
      await dismissPanel()
      if(ticket!==inspection||dialog.open)return
      filterLane('all')
      await inspect(present,true)
    }else{
      for(const b of section.querySelectorAll('button'))b.disabled=true
      progress.textContent='Rechecking the saved bytes and permissions…'
      let next
      try{
        next=await request('runs/'+run.id+'/attachments',{parent:m.id,edition:file.edition,digest:file.digest})
      }catch(error){
        if(!active())return
        progress.textContent='Check current warnings and rights before trying again.'
        reload.disabled=false
        reload.focus()
        if(error.status===409)throw Error('The review changed or the edition is already present. Reload files.')
        throw error
      }
      if(!active())return
      await dismissPanel()
      if(ticket!==inspection||dialog.open)return
      await openQuestion(question,next.run)
      if(run?.id!==next.run)return
    }
    if(!dialog.open&&selected===file.edition)$('reader').focus()
  }
  for(const f of listing.items){
    const card=el('section',undefined,'copy-review')
    const present=hits.some(h=>h.edition===f.edition)
    card.append(el('h3',f.title),
      el('p',f.edition+' · edition '+f.version+' · '+f.media),
      el('p','Status · '+f.warning+' · captured '+f.captured,f.warning==='unchecked'?'':'warning'),
      el('p','Permission · '+f.basis+(f.until?' · expires '+f.until:'')))
    if(f.original_sha256)card.append(el('code','File SHA-256 · '+f.original_sha256))
    card.append(el('code','Text SHA-256 · '+f.sha256),el('p',f.reader),
      button(present?'Inspect saved edition':'Open comparison',()=>pick(f)))
    section.append(card)
  }
  if(listing.next_cursor)section.append(button('Earlier files',()=>localFiles(m,listing.next_cursor)))
}

function attachmentForm(m){
  const file=field('Local file')
  file.input.type='file'
  file.input.accept='.txt,.pdf,text/plain,application/pdf'
  const format=field('Format',['text','pdf']),title=field('File title'),version=field('File edition')
  const lang=field('File language',['','en','tr'])
  const basis=field('Permission basis'),evidence=field('Rights evidence'),credit=field('Attribution'),limits=field('Restrictions')
  const end=field('First day without permission (UTC)')
  end.input.type='date'
  const check=label=>{
    const f=field(label)
    f.input.type='checkbox'
    return f
  }
  const consent=check('I may retain and display this file locally.')
  const index=check('I may include this file in local search.')
  const quote=check('I may export excerpts locally.')
  const lab=check('I have permission to share this record with local reviewers.')
  const host=check('I may retain this material on a private host.')
  const progress=el('p')
  progress.setAttribute('role','status')
  const ticket=inspection
  const save=button('Save separate edition',async()=>{
    const chosen=file.input.files[0]
    if(!chosen||!consent.input.checked||!basis.value.trim()||!version.value.trim()||!title.value.trim())
      throw Error('Choose a file, enter a title, edition and permission basis, then confirm local retention and display.')
    if(!chosen.size||chosen.size>(format.value==='text'?8:25)*1024*1024)
      throw Error('Choose a nonempty UTF-8 text file up to 8 MiB or a digital PDF up to 25 MiB.')
    if(!end.input.validity.valid)throw Error('Check the permission end date.')
    const rights={basis:basis.value.trim(),evidence:evidence.value.trim(),attribution:credit.value.trim(),limits:limits.value.trim(),
      until:end.value?end.value+'T00:00:00Z':'',retain:true,display:true,index:index.input.checked,quote:quote.input.checked,lab:lab.input.checked,host:host.input.checked}
    const body=new FormData()
    body.set('metadata',JSON.stringify({parent:m.id,title:title.value.trim(),version:version.value.trim(),language:lang.value,format:format.value,rights}))
    body.set('file',chosen,'source')
    save.disabled=back.disabled=true
    progress.textContent='Checking the file…'
    const active=()=>ticket===inspection&&save.isConnected&&$('modal').open
    let result
    try{
      result=await request('editions/'+m.id+'/artifacts',body)
    }catch(error){
      if(!active())return
      progress.textContent='Check the format, helper and current permissions. Reload the list before retrying an interrupted save.'
      save.disabled=back.disabled=false
      throw error
    }
    if(active())await localFiles(m,'',result.edition)
  },true)
  const back=button('Back to files',()=>localFiles(m))
  panel('Attach a local file',el('h2',m.title),el('p','Source record · '+m.id+' · edition '+m.version),
    el('p','Choose UTF-8 text up to 8 MiB or a digital PDF up to 25 MiB. PDFs need the isolated helper. Enter the file’s own details. No decision or quotation will transfer.'),
    file.label,format.label,title.label,version.label,lang.label,basis.label,
    detail('Permission details and expiration',evidence.label,credit.label,limits.label,end.label),
    consent.label,index.label,quote.label,lab.label,host.label,progress,row(save,back))
  file.input.focus()
}

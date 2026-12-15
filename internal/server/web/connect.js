// SPDX-License-Identifier: Apache-2.0
'use strict'

// Never populate a public field from a private question. Only the owner can
// authorize an exact plan. Provider inputs never enter a plan or URL here.
function localize(en,tr){return language==='tr'?tr:en}

async function connections(){
  const cap=await request('capabilities')
  const configured=cap.sources.filter(x=>x.configured)
  const title=localize('Search sources','Kaynaklarda ara')
  const status=el('p',configured.length?
    localize('Review each public request. Coverage and live checks vary by operation.','Her açık isteği inceleyin. Kapsam ve canlı doğrulama işleme göre değişir.'):
    localize('Local only. An operator can enable reviewed profiles at startup with --connect.','Yalnızca yerel. İşletmeci, incelenmiş kaynakları başlangıçta --connect ile açabilir.'))
  panel(title,status,button(localize('Recurring searches','Düzenli aramalar'),savedWatches))
  const root=$('panel')
  if(!question){
    root.append(el('p',localize('First save a question using Search locally. The library can be empty.','Önce Yerel ara ile bir soru kaydedin. Kütüphane boş olabilir.')))
  }else{
    const chosen=question.id
    const practice=button(localize('Preview offline exercise','Çevrimdışı örneği önizle'),()=>previewPublic({mode:'practice',pages:1,question:chosen,routes:[]}))
    root.append(el('p',localize('Use the saved question for local ranking. Public terms start blank.','Kayıtlı soru yerel sıralama için kullanılır. Dışarı gönderilecek alanlar boş başlar.')),practice)
    if(configured.length){
      const source=field(localize('Provider','Sağlayıcı'),configured.map(x=>x.id))
      const op=field(localize('Operation','İşlem'),[])
      const terms=field(localize('Public terms','Herkese açık terimler'))
      const id=field(localize('Public identifier','Açık tanımlayıcı'))
      const tag=field(localize('Field or tag','Alan veya etiket'))
      const variant=field(localize('Public query language (optional)','Açık sorgu dili (isteğe bağlı)'),['','en','tr'])
      const pages=field(localize('Pages per route','Kaynak başına sayfa'),['1','2','3','4'])
      const context=field(localize('HN items after root or recent list','HN kökü veya güncel listeden sonraki öğe sayısı'),['0','2','5','10','15'])
      const digest=field(localize('Approved file SHA-256','Onaylı dosya SHA-256 değeri'))
      const hint=el('p')
      const routes=field(localize('Routes to review (JSON)','İncelenecek istekler (JSON)'),'textarea')
      routes.input.rows=5
      routes.input.spellcheck=false
      routes.input.value='[]'
      const describe=()=>{
        const entry=configured.find(x=>x.id===source.value)
        const notes=[entry.id,entry.input]
        if(entry.id==='hn_search')notes.push('story / comment')
        if(op.value==='search'){
          if(entry.id==='crossref'||entry.id==='crossref_polite')notes.push(localize('Use tag “topic” for up to 10 journal articles per page.','Sayfa başına en fazla 10 dergi makalesi için “topic” etiketini kullanın.'))
          if(entry.id==='arxiv')notes.push(localize('Use tag “topic” for up to 10 preprints per page.','Sayfa başına en fazla 10 ön baskı için “topic” etiketini kullanın.'))
          if(entry.id==='openalex')notes.push(localize('Tag “topic” selects up to 10 works per page. First add a free lookup in this plan to check the balance.','“topic” etiketi sayfada en fazla 10 eser seçer. Bakiyeyi doğrulamak için önce aynı plana ücretsiz kimlik sorgusu ekleyin.'))
        }
        if(entry.id==='openalex'&&op.value==='resolve')notes.push(localize('Use tag “citation” with a public DOI for one work. Leave terms empty.','Tek bir eser için açık DOI ile “citation” etiketini kullanın. Terimleri boş bırakın.'))
        variant.label.hidden=op.value!=='search'||!['crossref','crossref_polite','openalex','arxiv'].includes(entry.id)
        if(variant.label.hidden)variant.input.value=''
        hint.textContent=notes.join(' · ')
      }
      const refresh=()=>{
        const entry=configured.find(x=>x.id===source.value)
        op.input.replaceChildren(...entry.operations.map(x=>new Option(x,x)))
        terms.input.value=id.input.value=tag.input.value=variant.input.value=''
        describe()
      }
      op.input.onchange=describe
      source.input.onchange=refresh
      refresh()
      const list=()=>{
        let v
        try{v=JSON.parse(routes.value)}catch{}
        if(!Array.isArray(v))throw Error(localize('Supply an array of routes.','Bir istek listesi girin.'))
        return v
      }
      const current=()=>{
        const a={provider:source.value,operation:op.value}
        if(!variant.label.hidden&&variant.value)a.language=variant.value
        for(const [k,v] of Object.entries({terms,id,tag}))if(v.value.trim())a[k]=v.value.trim()
        return a
      }
      const add=button(localize('Add route','İstek ekle'),()=>{
        routes.input.value=JSON.stringify([...list(),current()],null,2)
        routes.input.focus()
      })
      const check=probe=>{
        const picked=list()
        const plan={mode:'connected',question:chosen,pages:Number(pages.value),routes:picked.length?picked:[current()]}
        if(Number(context.value))plan.context_items=Number(context.value)
        if(digest.value)plan.file_sha256=digest.value
        if(probe)plan.probe=true
        return previewPublic(plan)
      }
      root.append(el('h2',localize('Public search','Açık kaynak araması')),row(source.label,op.label),hint,
        terms.label,row(id.label,tag.label),variant.label,add,routes.label,
        el('p',localize('A nonempty list replaces the form above. Check each route. Never enter keys, private text or private identifiers.','Dolu liste üstteki formun yerine geçer. Her isteği inceleyin. Anahtar, özel metin veya özel kimlik girmeyin.')),
        row(pages.label,context.label),detail(localize('One permitted copy','İzinli tek kopya'),digest.label),
        row(button(localize('Preview public search','Dış aramayı önizle'),()=>check(false),true),
          button(localize('Preview one test','Tek denemeyi önizle'),()=>check(true))))
    }
  }
  for(const src of configured.filter(s=>s.input!=='none')){
    const label=field(src.id+' · '+src.input)
    label.input.type='password'
    label.input.autocomplete='off'
    label.input.spellcheck=false
    const save=async (remove,load=false)=>{
      const input={operation:crypto.randomUUID(),provider:src.id,remove}
      if(load)input.load=true;else if(!remove)input.value=label.value
      label.input.value=''
      try{await request('owner/connection-input',input)}
      finally{delete input.value}
      await connections()
    }
    const expires=cap.inputs_until[src.id]
    root.append(detail(src.id+' · '+(expires?'•••• · '+expires:localize('Not set','Tanımsız')),
      el('p',localize('In memory for 15 minutes. A server operator can read it. Use a registered public service address for NCBI. Its converter sends this address in the request URL.','15 dakika bellekte tutulur. Sunucu işletmecisi okuyabilir. NCBI için kayıtlı açık hizmet adresi kullanın. Dönüştürücü adresi istek URL’sine ekler.')),
      label.label,row(button(localize('Set or rotate','Ayarla veya değiştir'),()=>save(false)),button(localize('Remove','Sil'),()=>save(true)),...(cap.runtime_inputs?[button(localize('Load protected input','Korumalı girdiyi yükle'),()=>save(false,true))]:[]))))
  }
  root.append(detail(localize('All sources and restrictions','Tüm kaynaklar ve kısıtlar'),...cap.sources.map(s=>el('p',s.id+' · '+s.reason+' · '+s.expires))))
}

// A literal title check is a reading aid. Always retain the full list and gaps.
function titleScreen(snapshot,root){
  const groups=new Map()
  for(const o of snapshot.observations||[]){
    if(!o.fields?.title_terms)continue
    const [matched,total]=o.fields.title_terms.split('/')
    if(!groups.has(o.provider))groups.set(o.provider,{seen:new Set(),all:new Set()})
    const group=groups.get(o.provider)
    group.seen.add(o.edition)
    if(matched===total)group.all.add(o.edition)
  }
  if(!groups.size)return
  const counts=Array.from(groups,([name,x])=>name+' '+x.all.size+'/'+x.seen.size)
  root.append(el('p',localize('Titles with all words from at least one public query','En az bir açık sorgunun tüm sözcüklerini içeren başlıklar')+' · '+counts.join(' · ')))
}

function scholarlyDetails(out,h,m){
  if(run.mode!=='connected'||!['arxiv','openalex','crossref','crossref_polite'].includes(h.source))return
  const obs=(run.observations||[]).filter(o=>o.edition===m.id&&o.provider===h.source)
  for(const o of obs){
    const f=o.fields||{}
    const block=detail([o.provider,f.work_type||m.kind,o.variant,o.rank_reason].filter(Boolean).join(' · '))
    const fact=(en,tr,v)=>{if(v)block.append(el('p',localize(en,tr)+' · '+v))}
    fact('Source identifier','Kaynak kimliği',o.native)
    fact('Observed','Gözlem',o.captured)
    fact('Date basis','Tarih alanı',o.time_basis)
    fact('Revision','Güncelleme',f.revision_time)
    fact('Journal','Dergi',f.journal)
    fact('Authors','Yazarlar',f.authors)
    fact('Reported journal DOI, verify the relationship','Bildirilen dergi DOI’si, ilişkiyi doğrulayın',f.journal_doi)
    fact('OpenAlex retraction flag','OpenAlex geri çekme işareti',f.retraction_flag)
    fact('OpenAlex pulled flag','OpenAlex kaldırma işareti',f.pulled_flag)
    fact('Source credit','Kaynak atfı',m.rights?.attribution)
    fact('Use limits','Kullanım sınırları',m.rights?.limits)
    if(f.title_terms)block.append(el('p',localize('Distinct public words in title','Başlıktaki farklı açık sorgu sözcükleri')+' · '+f.title_terms+' · '+localize('Exact words only. Review relevance and notices.','Yalnızca tam sözcükler. İlgiyi ve düzeltmeleri inceleyin.')))
    out.append(block)
  }
}

async function previewPublic(plan){
  const view=await request('discoveries',{plan})
  const external=plan.mode==='connected'
  const title=external?localize('Review before sending','Göndermeden önce inceleyin'):localize('Offline exercise','Çevrimdışı örnek')
  const go=button(external?localize('Allow and send','İzin ver ve gönder'):localize('Run offline exercise','Çevrimdışı örneği çalıştır'),async()=>{
    go.disabled=true
    const job=await request('discoveries',{plan,confirm:view.digest})
    await watchJob(job.job,plan)
  },true)
  const caution=external?localize('Only confirm authorized public requests and permitted storage on this installation.','Yalnızca izinli açık sorguları ve bu kurulumda saklama hakkını onaylayın.'):localize('Two fictional titles and a simulated gap. No external requests.','İki kurgusal başlık ve örnek bir kapsama açığı. Dış istek yok.')
  panel(title,el('h2',title),el('p',caution,'warning'),el('p',view.notice),
    ...view.destinations.map(x=>el('p',x)),el('p',JSON.stringify(view.plan)),
    el('p',localize('Session inputs','Oturum girdileri')+' · '+(view.session_inputs.join(', ')||'—')),
    el('p',view.remaining.daily+' '+localize('attempts left','istek kaldı')+' · '+view.remaining.daily_bytes+' B · $0 · '+view.expires),
    ...view.forecast.map(x=>el('p',x.pool+' · '+x.spacing_ms+' ms · '+x.response_bytes+' B · '+x.stop)),
    row(go,button(localize('Back','Geri'),production?savedWatches:connections)))
  if(!plan.probe&&!plan.file_sha256&&!view.session_inputs.length&&plan.pages===1&&!plan.base&&!plan.context_items&&(plan.routes||[]).length<=1)$('panel').append(scheduleForm(plan))
  if(external&&!plan.probe&&!plan.file_sha256&&!view.session_inputs.length)
    $('panel').append(button(localize('Delegate this search once','Aramaya tek seferlik yetki ver'),()=>authorizeApp(view)))
}

async function watchJob(id,plan){
  const status=el('p',id)
  status.setAttribute('role','status')
  const cancel=button(localize('Cancel job','İşi iptal et'),async()=>{
    cancel.disabled=true
    await request('jobs/'+id+'/cancel',{})
  })
  panel(localize('Research job','Araştırma işi'),status,cancel,el('p',localize('Closing this view leaves the job running.','Bu görünümü kapatmak işi durdurmaz.')))
  for(let i=0;i<75&&status.isConnected;i++){
    const job=await request('jobs/'+id)
    if(!status.isConnected)return
    status.textContent=production?job.state+' · '+(job.pages_processed||0)+' pages processed':id+' · '+job.state+' · '+(job.pages_processed||0)
    if(job.state!=='running'){
      cancel.disabled=true
      if(job.run){
        const q=await request('searches/'+plan.question)
        if(!status.isConnected)return
        await dismissPanel()
        await openQuestion(q,job.run)
      }
      return
    }
    await new Promise(resolve=>setTimeout(resolve,1000))
  }
}

async function authorizeApp(view){
  const session=await request('session')
  const scope=['records:read','search:local']
  if(view)scope.push('discovery:run','search:public')
  const choices=['import:write','passages:read','review:read','export:create','capacity:read','monitor:read']
  if(!view&&!production)choices.push('discovery:run')
  if(production)choices.push('notes:write','bibliography:read')
  const approved=production?field('Exact public question or DOI'):null
  const targets=production?profile.sources.filter(s=>s.configured&&s.input==='none'&&['arxiv','crossref','datacite','openaire','hn_search','trdizin','github','stack','nasa','mit','trt','w3c','doaj'].includes(s.id)).map(s=>[s.id,check(providerName(s.id))]):[]
  const budget=field('Maximum requests',['3','1','2','6','12'])
  const consent=targets.length?check('Allow this client to disclose the public terms once'):null
  const disclosure=targets.length?detail('Allow one public search',el('p','The agent may send this exact public topic or identifier once. Permit storage of metadata. One page per source, up to 6 MiB in 30 seconds. No file, model, key or paid operation.'),approved.label,row(...targets.map(([,v])=>v.label)),budget.label,consent.label):null
  const optional=choices.map(name=>{
    const item=field(name)
    item.input.type='checkbox'
    return [name,item]
  })
  const minutes=field(localize('Minutes','Dakika'),['5','15','30','60'])
  const title=localize('Application access','Uygulama erişimi')
  const revoke=async actor=>{
    await request('owner/revoke-client',{actor})
    panel(title,el('p',localize('Access revoked','Yetki kaldırıldı')))
  }
  const actor=field(localize('Client ID','İstemci kimliği'))
  const issue=button(localize('Grant access','Erişim ver'),async()=>{
    issue.disabled=true
    const scopes=scope.concat(optional.filter(([,v])=>v.input.checked).map(([k])=>k))
    const data={operation:crypto.randomUUID(),library:session.library,minutes:Number(minutes.value),scopes}
    if(view)Object.assign(data,{plan:view.plan,confirm:view.digest})
    const ids=targets.filter(([,v])=>v.input.checked).map(([id])=>id)
    if(consent&&(approved.value.trim()||ids.length||consent.input.checked)){
      if(!consent.input.checked||!disclosure.open){issue.disabled=false;throw Error('Review and approve the public search or clear its fields.')}
      if(!ids.length||!approved.value.trim()){issue.disabled=false;throw Error('Select sources and enter an exact public question.')}
      scopes.push('discovery:run','research:public')
      data.research=[{query:approved.value.trim(),sources:ids,requests:+budget.value,bytes:6291456,seconds:30}]
    }
    let grant
    try{grant=await request('owner/operational-clients',data)}
    finally{issue.disabled=false}
    const token=field(localize('One-time display','Tek seferlik gösterim'))
    token.input.type='password'
    token.input.readOnly=true
    token.input.dataset.sensitive='true'
    token.input.autocomplete='off'
    token.input.value=grant.token
    panel(title,el('p',grant.actor+' · '+grant.expires),el('p',grant.scopes.join(', ')),token.label,
      button(localize('Reveal for 30 seconds','30 saniyeliğine göster'),()=>{
        token.input.type='text'
        token.input.select()
        setTimeout(()=>{token.input.value=''},30000)
      }),button(localize('Revoke this client','Bu istemciyi iptal et'),()=>revoke(grant.actor)))
  },true)
  panel(title,el('h2',localize('Dedicated library only','Yalnızca ayrılmış kütüphane')),
    el('p',localize('This app can read every saved question and record, including future imports. For sharing one reviewed result, use Snapshot access. Export also requires passages and review access.','Uygulama tüm soruları, kayıtları ve daha sonra eklenenleri okuyabilir. Tek bir sonucu paylaşmak için anlık görüntü erişimini kullanın. Dışa aktarma için pasaj ve inceleme erişimi de gerekir.'),'warning'),
    el('p',session.library+' · '+scope.join(', ')),el('p',production?'Local access by default':view?JSON.stringify(view.plan):localize('No provider requests','Sağlayıcı isteği yok')),
    ...optional.map(([,v])=>v.label),...(disclosure?[disclosure]:[]),minutes.label,issue,detail(localize('Revoke by client ID','Kimlikle iptal'),actor.label,button(localize('Revoke','İptal et'),()=>revoke(actor.value.trim()))))
}

async function savedWatches(){
  const state=await request('watches')
  panel(localize('Recurring searches','Düzenli aramalar'),
    el('p',state.enabled?localize('Only confirmed schedules can run.','Yalnızca onaylanan aramalar çalışabilir.'):
      localize('Stopped. Starting the service with --watches enables previously approved schedules.','Kapalı. Hizmeti --watches ile başlatmak daha önce onaylanan görevleri etkinleştirir.')))
  if(!state.watches.length)$('panel').append(el('p',localize('No schedules saved. Start with a search preview.','Kayıtlı görev yok. Bir aramayı önizleyin.')))
  for(const w of state.watches){
    if(production&&w.request.plan.mode!=='connected')continue
    const control=action=>async()=>{
      await request('watches/'+w.id+'/control',{action})
      await savedWatches()
    }
    const buttons=row()
    if(w.state==='active')buttons.append(button(localize('Pause','Duraklat'),control('pause')))
    if(w.state==='paused')buttons.append(button(localize('Resume','Sürdür'),control('resume')))
    if(w.state!=='revoked')buttons.append(button(localize('Revoke permanently','Kalıcı olarak iptal et'),control('revoke')))
    if(state.enabled&&w.state==='active'&&Date.parse(w.next)<=Date.now())buttons.append(button(localize('Run due search','Zamanı gelen aramayı çalıştır'),async()=>{
      const job=await request('watches/'+w.id+'/run',{})
      await watchJob(job.job,w.request.plan)
    }))
    $('panel').append(el('h2',w.id+' · '+w.state),el('p',production?(w.request.plan.routes||[]).map(r=>providerName(r.provider)+' · '+(r.terms||r.id||'latest updates')).join(', '):JSON.stringify(w.request)),
      el('p',localize('Next slot','Sonraki çalışma')+' · '+w.next),buttons,
      ...w.history.map(h=>el('p',h.started+' · '+h.state+' · '+h.attempts+' · '+h.bytes+' B · '+(h.run||'—'))))
  }
}

function scheduleForm(plan){
  const hours=field(localize('Hours between searches','Arama aralığı (saat)'),['24','48','168','6'])
  const count=field(localize('Maximum starts','Azami istek'),['2','4','7','14','28'])
  const auto=field(localize('Run automatically when enabled','Etkinleştirildiğinde otomatik çalıştır'))
  auto.input.type='checkbox'
  return detail(localize('Review a recurring search','Düzenli aramayı incele'),row(hours.label,count.label),auto.label,
    button(localize('Dry run','Göndermeden dene'),async()=>{
      const req={plan,hours:Number(hours.value),attempts:Number(count.value),bytes:Number(count.value)*1048576,
        first:new Date(Date.now()+600000).toISOString(),expires:new Date(Date.now()+28*86400000).toISOString(),automatic:auto.input.checked}
      const preview=await request('watches',{request:req})
      panel(localize('Schedule preview','Görev önizlemesi'),el('p',preview.notice,'warning'),
        el('p',production?'Every '+req.hours+' hours · '+req.attempts+' starts · expires '+req.expires:JSON.stringify(req)),el('p',preview.destinations.join(' · ')),el('p',preview.retention.join(' · ')),
        el('p',localize('At most one request and 1 MiB per slot. No paid usage.','Her çalışmada en fazla bir istek ve 1 MiB. Ücretli kullanım yok.')),
        button(localize('Authorize this schedule','Bu göreve izin ver'),async()=>{
          await request('watches',{request:req,confirm:preview.digest})
          await savedWatches()
        }),button(localize('Back','Geri'),production?savedWatches:connections))
    }))
}

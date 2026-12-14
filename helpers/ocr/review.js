// SPDX-License-Identifier: Apache-2.0
'use strict'
;(() => {
const $ = id => document.getElementById(id)
const text = (id, value) => { $(id).textContent = value }
const encoder = new TextEncoder()
const maximum = 16 * 1024 * 1024
const packs = {
  eng: '7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2',
  tur: '7393381111e1152420fc4092cb44eef4237580d21b92bf30d7d221aad192c6b7'
}
const pending = 'visual review required'
const checked = 'visually checked transcription'
const alias = /^[a-z][a-z0-9_-]{1,30}$/
const invalid = /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f\u202a-\u202e\u2066-\u2069]/u
const validText = s => typeof s === 'string' && s.trim().length > 0 &&
  encoder.encode(s).byteLength <= 65536 && !invalid.test(s) && !/^(%PDF-|MZ)/.test(s) &&
  !/[\ud800-\udfff]/u.test(s)
const int = (v, lo, hi) => Number.isInteger(v) && v >= lo && v <= hi
function expect(condition) {
  if (!condition) throw new Error('Compare the original files again.')
}
function fields(record, allowed) {
  expect(record && typeof record === 'object' && !Array.isArray(record) &&
    Object.keys(record).every(k => allowed.includes(k)))
}
async function hash(bytes) {
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256',bytes))
  return Array.from(digest, b => b.toString(16).padStart(2,'0')).join('')
}

// Sort plain-record keys, preserve word order and use the same escapes and
// single final line break as the CLI. Inputs have already passed shape limits.
function canonical(record) {
  const json = JSON.stringify(record, (_, v) => {
    if (!v || typeof v !== 'object' || Array.isArray(v)) return v
    return Object.fromEntries(Object.keys(v).sort().map(k => [k, v[k]]))
  })
  return json.replace(/[<>&\u2028\u2029]/g, c =>
    '\\u' + c.charCodeAt(0).toString(16).padStart(4,'0')) + '\n'
}
const fingerprint = record => hash(encoder.encode(canonical(record)))

async function inspect(bytes, plane) {
  const raw = new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(bytes)
  const source = JSON.parse(raw)
  fields(source,['schema','engine','language','model_sha256','source_sha256','reading_sha256',
    'page','dpi','orientation','crop','quality','words','review','reviewer','reviewed',
    'corrected','review_sha256'])
  const {schema,engine,language,model_sha256,source_sha256,reading_sha256,page,dpi,
    orientation,crop,quality,words,review,reviewer,reviewed,corrected,review_sha256} = source
  expect(schema === 'ocr/2' && engine === 'Tesseract 5.5.5' &&
    (language === 'eng' || language === 'tur') && packs[language] === model_sha256 &&
    int(page,1,200) && dpi === 300 && orientation === 0 &&
    quality === 'suspect · check signs, units and columns')
  expect(Array.isArray(crop) && crop.length === 4 && crop[0] === 0 && crop[1] === 0)
  const [, , w, h] = crop
  expect(int(w,1,4096) && int(h,1,4096) && w*h === plane.length)
  expect(typeof source_sha256 === 'string' && source_sha256 === await hash(plane))
  expect(typeof reading_sha256 === 'string')
  if (words !== undefined) {
    expect(Array.isArray(words) && int(words.length,1,20000))
    for (const item of words) {
      fields(item,['text','confidence','box'])
      const {text,confidence,box} = item
      expect(typeof text === 'string' && text.length > 0 && !invalid.test(text) &&
        !/[\r\n\ud800-\udfff]/u.test(text) && encoder.encode(text).length <= 4096)
      expect(int(confidence,0,100) && Array.isArray(box) && box.length === 4)
      const [left,top,right,bottom] = box
      expect(int(left,0,w-1) && int(top,0,h-1) && int(right,left+1,w) && int(bottom,top+1,h))
    }
  }
  const machine = {schema,engine,language,model_sha256,source_sha256,page,dpi,orientation,
    crop,quality,words,review:pending}
  expect(await fingerprint(machine) === reading_sha256)
  const result = {...machine,reading_sha256}
  if (review === checked) {
    expect(typeof reviewer === 'string' && alias.test(reviewer) && validText(corrected))
    expect(typeof reviewed === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/.test(reviewed) &&
      new Date(reviewed).toISOString().replace('.000Z','Z') === reviewed &&
      reviewed !== '0001-01-01T00:00:00Z')
    Object.assign(result,{review,reviewer,reviewed,corrected})
    expect(typeof review_sha256 === 'string' && await fingerprint(result) === review_sha256)
    result.review_sha256 = review_sha256
  }
  // Reject duplicate fields, additions, altered escape sequences and partial records.
  expect(canonical(result) === raw)
  return result
}


let record = null, position = 0, generation = 0, saving = false
function renderPlane(plane, w, h) {
  const canvas = $('pixels')
  canvas.width = w
  canvas.height = h
  const ctx = canvas.getContext('2d',{alpha:false})
  const data = ctx.createImageData(w,h)
  for (let i=0,j=0; i<plane.length; i++,j+=4) {
    data.data[j] = data.data[j+1] = data.data[j+2] = plane[i]
    data.data[j+3] = 255
  }
  ctx.putImageData(data,0,0)
  data.data.fill(0)
  $('overlay').setAttribute('viewBox',[0,0,w,h].join(' '))
}

function selectWord(index) {
  const words = record?.words
  if (!words?.length) return
  position = Math.min(words.length-1,Math.max(index,0))
  const word = words[position]
  const [x,y,r,b] = word.box
  const width = r-x, height = b-y
  const original = $('pixels')
  const scale = original.clientWidth / original.width
  const pad = 3/scale
  $('overlay').setAttribute('visibility',$('outline').checked ? 'visible' : 'hidden')
  for (const id of ['halo','area']) {
    const rect = $(id)
    for (const [k,n] of Object.entries({x:x-pad,y:y-pad,width:width+2*pad,height:height+2*pad})) rect.setAttribute(k,n)
  }
  const viewport = $('viewport')
  viewport.scrollLeft = scale*(x+r)/2 - viewport.clientWidth/2
  viewport.scrollTop = scale*(y+b)/2 - viewport.clientHeight/2
  // Include adjacent punctuation in the detail and outline the exact bounds.
  const detail = $('detail')
  const margin = Math.max(6,Math.ceil(height/2))
  const zoom = Math.min(8,1000/(width+2*margin),448/(height+2*margin))
  detail.width = Math.ceil(zoom*(width+2*margin))
  detail.height = Math.ceil(zoom*(height+2*margin))
  const ctx = detail.getContext('2d',{alpha:false})
  ctx.fillStyle = 'white'
  ctx.fillRect(0,0,detail.width,detail.height)
  ctx.drawImage(original,x-margin,y-margin,width+2*margin,height+2*margin,
    0,0,(width+2*margin)*zoom,(height+2*margin)*zoom)
  ctx.strokeStyle = '#b74908'
  ctx.lineWidth = Math.max(1,detail.width/160)
  if ($('outline').checked) {
    const inset = margin*zoom-ctx.lineWidth
    ctx.strokeRect(inset,inset,width*zoom+2*ctx.lineWidth,height*zoom+2*ctx.lineWidth)
  }
  $('position').value = position+1
  const control = document.activeElement
  $('prev').disabled = position === 0
  $('next').disabled = position === words.length-1
  if ((control === $('prev') || control === $('next')) && control.disabled) $('position').focus()
  text('word',word.text)
  text('region','Word '+(position+1)+' · '+x+', '+y+' to '+r+', '+b+' px')
  text('score','Engine score '+word.confidence+' / 100')
  detail.setAttribute('aria-label','Scan detail around word '+(position+1)+' of '+words.length)
}
$('outline').onchange = () => selectWord(position)
window.addEventListener('resize', () => selectWord(position))
$('prev').onclick = () => selectWord(position-1)
$('next').onclick = () => selectWord(position+1)
$('position').onchange = event => {
  const n = event.target.valueAsNumber
  selectWord(Number.isInteger(n) ? n-1 : position)
}
$('zoom').onchange = event => {
  $('sheet').dataset.scale = event.target.value
  selectWord(position)
}
$('pixels').onclick = event => {
  if (!record?.words?.length) return
  const rect = $('pixels').getBoundingClientRect()
  const px = (event.clientX-rect.x)*$('pixels').width/rect.width
  const py = (event.clientY-rect.y)*$('pixels').height/rect.height
  const i = record.words.findIndex(({box:[x,y,r,b]}) => x<=px && px<r && y<=py && py<b)
  if (i >= 0) selectWord(i)
}


function clear() {
  generation++
  record = null
  position = 0
  saving = false
  for (const id of ['scan','record','correction','alias','position']) $(id).value = ''
  for (const id of ['status','result','error','scanState','recordState','sourceHash','readingHash',
    'modelHash','word','score','region','title','state','dimensions','language','reviewed','engineText','total']) text(id,'')
  for (const id of ['pixels','detail']) {
    $(id).width = $(id).height = 1
    $(id).removeAttribute('aria-label')
  }
  $('pixels').setAttribute('aria-label','Original scan with selected word outlined')
  $('overlay').removeAttribute('viewBox')
  for (const id of ['halo','area']) {
    for (const key of ['x','y','width','height']) $(id).removeAttribute(key)
  }
  $('position').removeAttribute('max')
  $('zoom').value = $('sheet').dataset.scale = '1'
  $('receipts').open = $('original').open = false
  $('compared').checked = false
  $('save').disabled = $('clear').disabled = $('open').disabled = true
  $('review').hidden = true
  $('start').hidden = false
  $('chooseScan').disabled = $('chooseRecord').disabled = false
}

function show() {
  const reviewed = record.review === checked
  const [, , w,h] = record.crop
  const count = record.words?.length || 0
  const joined = (record.words || []).map(v => v.text).join(' ')
  text('title','Physical page '+record.page)
  text('dimensions',w+' × '+h+' px · 300 dpi')
  text('state',reviewed ? 'Visually checked transcription' : 'Visual review required')
  text('language',(record.language === 'tur' ? 'Turkish' : 'English')+' · '+record.engine)
  text('sourceHash',record.source_sha256)
  text('readingHash',record.reading_sha256)
  text('modelHash',record.model_sha256)
  text('engineText',joined || 'No words were found. Review the entire scan manually.')
  $('show').hidden = !count
  $('outline').checked = true
  $('overlay').setAttribute('visibility',count ? 'visible' : 'hidden')
  $('controls').hidden = $('detail').parentElement.hidden = !count
  $('position').max = count
  text('total','of '+count)
  $('form').hidden = reviewed
  $('prior').hidden = !reviewed
  $('correction').readOnly = reviewed
  $('correction').value = reviewed ? record.corrected : (validText(joined) ? joined : '')
  if (reviewed) text('reviewed','Recorded by '+record.reviewer+' · '+record.reviewed)
  $('review').hidden = false
  $('start').hidden = true
  text('status','')
  selectWord(0)
  $('title').focus()
}

function dirty() {
  $('compared').checked = false
  text('result','')
  ready()
}
function ready() {
  $('save').disabled = saving || !record || record.review !== pending || !$('compared').checked ||
    !alias.test($('alias').value) || !validText($('correction').value)
}
$('correction').oninput = $('alias').oninput = dirty
$('compared').onchange = () => {
  ready()
  if ($('compared').checked && $('save').disabled) {
    text('result','Check the alias and enter a nonempty transcription of at most 65,536 UTF-8 bytes.')
  }
}
$('save').onclick = async () => {
  ready()
  if ($('save').disabled) return
  const current = generation
  const review = {...record,review:checked,reviewer:$('alias').value,
    corrected:$('correction').value,reviewed:new Date().toISOString().replace(/\.\d{3}Z$/,'Z')}
  saving = true
  ready()
  try {
    review.review_sha256 = await fingerprint(review)
    if (current !== generation || !$('compared').checked || review.corrected !== $('correction').value ||
        review.reviewer !== $('alias').value) return
    const body = new Blob([canonical(review)],{type:'application/json'})
    expect(body.size <= maximum)
    const link = document.createElement('a')
    const url = URL.createObjectURL(body)
    link.href = url
    link.download = 'transcription-p'+record.page+'-'+review.review_sha256.slice(0,12)+'.json'
    link.click()
    setTimeout(() => URL.revokeObjectURL(url),1000)
    $('compared').checked = false
    text('result','Download requested. Keep the new review with both originals. Recheck it with the local OCR command.')
  } catch {
    if (current === generation) text('result','Download unavailable. Keep the originals and retry.')
  } finally {
    if (current === generation) {
      saving = false
      ready()
    }
  }
}


if (location.protocol !== 'file:' || self !== top || !window.crypto?.subtle) {
  text('error','Open this page directly from disk in a browser with local SHA-256 support.')
  return
}
clear()
text('local','Use only files you have permission to inspect. Both files stay on this device.')
for (const [button,input] of [['chooseScan','scan'],['chooseRecord','record']]) {
  $(button).onclick = () => $(input).click()
  $(input).onchange = () => {
    generation++
    text('error','')
    const file = $(input).files[0]
    if (file && !(file.size > 0 && file.size <= maximum)) {
      $(input).value = ''
      text('error','Choose a nonempty file up to 16 MiB.')
    }
    text(input+'State',$(input).files.length ? 'File selected' : '')
    $('open').disabled = !$('scan').files.length || !$('record').files.length
    $('clear').disabled = !$('scan').files.length && !$('record').files.length
  }
}
$('clear').onclick = () => {
  clear()
  $('chooseScan').focus()
  text('status','Working copy cleared.')
}
window.addEventListener('pagehide',clear)
$('open').onclick = async () => {
  const current = ++generation
  $('open').disabled = $('chooseScan').disabled = $('chooseRecord').disabled = true
  text('status','Checking files…')
  const scan = $('scan').files[0], sidecar = $('record').files[0]
  let pixels, bytes
  try {
    pixels = new Uint8Array(await scan.arrayBuffer())
    bytes = new Uint8Array(await sidecar.arrayBuffer())
    expect(pixels.length === scan.size && bytes.length === sidecar.size)
    const value = await inspect(bytes,pixels)
    if (current !== generation) return
    record = value
    renderPlane(pixels,value.crop[2],value.crop[3])
    $('scan').value = $('record').value = ''
    show()
  } catch {
    if (current === generation) {
      clear()
      text('error','Review required. The files do not match a complete OCR reading. Compare the original page and its unmodified JSON again.')
      $('chooseScan').focus()
    }
  } finally {
    pixels?.fill(0)
    bytes?.fill(0)
  }
}
})()

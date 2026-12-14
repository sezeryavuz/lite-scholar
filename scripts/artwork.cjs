// SPDX-License-Identifier: Apache-2.0
// Original geometry for the CC BY 4.0 documentation figures. No external assets.
'use strict'
const fs=require('node:fs')
const assert=require('node:assert/strict')
const themes={
  light:['#f7f5ed','#fffefa','#182f2a','#155744','#52655c','#e4eee4','#ffe1a2','#ad560b','#a5b9ad','#fffefa'],
  dark:['#14201f','#1d2d2a','#fcfaf1','#88e4c5','#c2d2cb','#27403a','#27534d','#88e4c5','#628d82','#102720'],
  neutral:['#f7f6f2','#ffffff','#192627','#244c49','#465859','#e7eeec','#fbe6b5','#955118','#aabbb7','#ffffff']
}
const dir='docs/assets'
const serif='Georgia, Times New Roman, serif'
const sans='Arial, Helvetica, sans-serif'
const name='LiteScholar'
const question='shade canopy temperature'
const quote='Shade reduced noon canopy temperature by 2 C in plot A.'
const credit='A. Example · 2026 · ed. 2 · Results ¶1'
function figure(theme,narrow=false,diagram=false){
  const [bg,paper,ink,accent,soft,wash,amber,stroke,line,reverse]=themes[theme]
  const width=diagram?1040:narrow?440:1440
  const height=diagram?268:narrow?768:420
  const title=diagram?'LiteScholar data flow':'LiteScholar'
  const desc=diagram?'Local imports, practice data and approved provider records enter a private library. Inspect an edition, review a citation and replay the saved bytes offline.':
    `Search for ${question}. The selected revised preprint says “${quote}” Edition 1 is superseded. ${credit}.`
  const svg=[`<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img" aria-labelledby="title desc">`,
    '<!-- SPDX-License-Identifier: CC-BY-4.0 · LiteScholar contributors -->',
    `<title id="title">${title}</title><desc id="desc">${desc}</desc>`]
  const draw=s=>svg.push(s)
  const box=(x,y,w,h,r,fill,border='none',sw=1.5)=>draw(`<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${fill}" stroke="${border}" stroke-width="${sw}"/>`)
  const path=(d,color=accent,weight=2,fill='none')=>draw(`<path d="${d}" fill="${fill}" stroke="${color}" stroke-width="${weight}" stroke-linecap="round" stroke-linejoin="round"/>`)
  const circle=(x,y,r,fill,color='none',weight=2)=>draw(`<circle cx="${x}" cy="${y}" r="${r}" fill="${fill}" stroke="${color}" stroke-width="${weight}"/>`)
  const group=(x,y,make)=>{draw(`<g transform="translate(${x} ${y})">`);make();draw('</g>')}
  function text(x,y,value,size,color=ink,face=sans,weight=400,spacing=0){
    draw(`<text x="${x}" y="${y}" font-family="${face}" font-weight="${weight}" font-size="${size}" letter-spacing="${spacing}" fill="${color}">${value}</text>`)
  }
  const label=(x,y,value,color=accent)=>text(x,y,value,15,color,sans,700,1.7)
  const next=(x,y)=>group(x,y,()=>path('M-8 -7 0 0-8 7',accent,2.6))
  function query(x,y,w){
    group(x,y,()=>{
      box(0,0,w,68,34,paper,accent,2.4)
      circle(33,31,11,'none',accent,3)
      path('M41 39l10 10',accent,3)
      text(65,42,question,24,ink,sans,400,-.45)
    })
  }
  function choices(x,y,w){
    group(x,y,()=>{
      box(0,0,w,114,15,wash,accent,2.5)
      circle(29,30,13,accent)
      path('M23 30l4 4 8-9',reverse,2.7)
      label(54,35,'PREPRINT  ·  ED. 2')
      text(21,69,'Shade trial in plot A,',28,ink,serif)
      text(21,99,'revision',28,ink,serif)
      circle(28,145,9,'none',soft)
      text(51,150,'Shade and noon canopy',23,soft,serif)
      text(51,178,'temperature in plot B',23,soft,serif)
    })
  }
  function excerpt(x,y,w){
    group(x,y,()=>{
      const right=w-24
      box(38,0,w-38,243,14,wash,line)
      if(!narrow)label(56,31,'03   PASSAGE')
      text(right-221,31,'ED. 1',15,soft,sans,700,1.7)
      path(`M${right-161} 26h25`,soft,1.5)
      text(right-123,31,'Superseded',19,soft,sans,600)
      box(8,54,w-20,269,14,line)
      box(0,46,w-20,267,14,paper,accent,1.8)
      const x0=narrow?21:31
      text(x0,112,'Results',narrow?36:45,ink,serif,400,-1)
      box(w-129,80,81,34,5,accent)
      text(w-113,103,'ED. 2',17,reverse,sans,700,1.3)
      path(`M${x0} 131H${w-x0-20}`,line,1.5)
      const size=narrow?24:30
      box(x0-5,150,w-x0*2-12,82,5,amber,theme==='dark'?stroke:'none',2.3)
      text(x0+5,182,'[ Shade reduced noon canopy',size,ink,serif,400,-.35)
      text(x0+5,218,'temperature by 2 C in plot A. ]',size,ink,serif,400,-.35)
      if(theme!=='dark')path(`M${x0-3} 232H${w-x0-18}`,stroke,4)
      text(x0,278,credit,narrow?18:22,accent,sans,600,-.3)
    })
  }
  box(0,0,width,height,diagram?18:22,bg)
  if(diagram){
    for(const [y,from,to] of [[78,'Local files','UTF-8 · CSL · PDF'],[188,'Reviewed sources','Preview · consent · limits']]){
      box(24,y-44,260,88,12,paper,line)
      text(44,y-5,from,24,ink,serif)
      text(44,y+22,to,17,soft)
    }
    path('M284 78h28q16 0 16 16v24q0 16 16 16h39M284 188h28q16 0 16-16v-22q0-16 16-16')
    next(383,134)
    box(395,44,266,180,14,wash,accent)
    label(417,79,'PRIVATE LIBRARY')
    text(417,121,'SQLite FTS5',29,ink,serif)
    text(417,154,'Editions and passages',18,soft)
    text(417,183,'Decisions and gaps',18,soft)
    path('M661 134h95');next(756,134)
    box(768,44,248,180,14,paper,line)
    label(790,79,'OFFLINE')
    text(790,121,'Read and replay',27,ink,serif)
    text(790,154,'Browser or REST',18,soft)
    text(790,183,'Verified export',18,soft)
  }else if(narrow){
    path('M220 156V196M220 390V428',accent,2.4)
    path('M213 179l7 7 7-7M213 409l7 7 7-7',accent,2.4)
    text(24,72,name,65,ink,serif,700,-2.6)
    query(22,101,396)
    choices(24,200,392)
    excerpt(17,428,412)
  }else{
    path('M135 223H1350',accent,2.6)
    text(48,102,name,78,ink,serif,700,-3.1)
    label(55,144,'01   QUESTION')
    query(51,189,395)
    next(482,223)
    label(500,144,'02   PAPER')
    choices(497,166,330)
    next(869,223)
    excerpt(883,38,505)
    // A line drawing of a shaded row of seedlings. No measured quantities.
    group(54,354,()=>{
      circle(304,-26,19,theme==='dark'?wash:amber,stroke,2)
      path('M304-58v-8M273-52l-6-7M335-52l7-7M341-28h11M267-28h-11',stroke,2)
      path('M0 3Q95-11 193 2T385 2L385 21H0Z','none',0,wash)
      path('M0 3Q95-11 193 2T385 2',accent,1.8)
      for(const x of [62,119,176]){
        group(x,x===176?0:-3,()=>{
          path('M0 0v-25M0-19Q-22-15-22-35Q-3-35 0-19M0-24Q0-43 23-44Q21-25 0-24',accent,2.1,wash)
          path('M-12-27l12 8M12-35 0-24',accent,1.5)
        })
      }
      path('M27-5v-64M217 3v-72M11-73Q112-53 235-73l-13 12Q100-45 24-61Z',accent,2.2,wash)
    })
  }
  draw('</svg>')
  return svg.join('\n')+'\n'
}
function publish(file,body){
  const target=dir+'/'+file+'.svg'
  if(process.argv.includes('--write')){
    fs.mkdirSync(dir,{recursive:true})
    fs.writeFileSync(target,body)
  }else assert.equal(fs.readFileSync(target,'utf8'),body,file+' differs from its source')
}
for(const theme of Object.keys(themes)){
  publish('litescholar-'+theme,figure(theme))
  if(theme!=='neutral')publish('litescholar-narrow-'+theme,figure(theme,true))
}
publish('flow',figure('neutral',false,true))

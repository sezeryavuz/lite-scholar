"""CC0-1.0. Deterministic authored facts. Run deliberately to create a NEW benchmark version."""
import json
from pathlib import Path
from hashlib import sha256
from datetime import date, timedelta
from sys import argv

topics = [
 ("Does shade reduce noon canopy temperature in outdoor plots?", "Gölgeleme açık tarla koşullarında öğle saatlerinde bitki örtüsü sıcaklığını düşürüyor mu?",
  "shade|shading|shade net;canopy temperature|leaf temperature", "gölgeleme|gölge|gölge ağı;bitki örtüsü sıcaklığı|yaprak sıcaklığı", "outdoor plot","tarla", "greenhouse simulation of canopy temperature", "electronic shading controls for CT imaging"),
 ("Which open benchmarks measure latency on edge devices?", "Uç cihazlarda gecikmeyi ölçen açık kıyaslama veri kümeleri hangileri?",
  "edge devices|embedded board;latency|response time", "uç cihazlar|gömülü kart;gecikme|yanıt süresi","open benchmark","açık kıyaslama", "latency in cloud servers","edge detection in CT imaging"),
 ("Which street designs limit the urban heat island at night?", "Gece ısı adası etkisini hangi sokak tasarımları azaltır?",
  "urban heat island|urban warming;night|nocturnal", "ısı adası|kentsel ısınma;gece|geceleri","street","sokak", "night signals in island birds","urban heat island during summer days"),
 ("How do wetlands retain river sediment after floods?", "Sulak alanlar taşkın sonrası nehir tortusunu nasıl tutar?",
  "wetland|marsh;sediment|silt", "sulak alan|bataklık;tortu|mil","flood","taşkın","sediment deposits in pipes","wetland insect diversity"),
 ("What is the effect of pavement on bicycle vibration?", "Yol kaplaması bisiklet titreşimini nasıl etkiler?",
  "bicycle|cycle frame;vibration|oscillation", "bisiklet|bisiklet kadrosu;titreşim|salınım","pavement","yol kaplaması","bicycle theft records","vibration in motor vehicles"),
 ("How does room noise affect word recall?", "Oda gürültüsü sözcük hatırlamayı nasıl etkiler?",
  "room noise|classroom sound;word recall|lexical memory", "oda gürültüsü|sınıf sesi;sözcük hatırlama|kelime belleği","listening task","dinleme görevi","word recall under time pressure","room noise insulation")
]

def concepts(s):
    return [x.split('|') for x in s.split(';')]

def corpus(out):
    docs=[]; questions=[]; gold={}; watch=[]; roots=[]; comments=[]; timeline=[]; controls=[]
    for i,(en,tr,estr,tstr,setting,settingtr,negative,hard) in enumerate(topics):
        terms=[concepts(estr),concepts(tstr)]
        for j in range(60):
            fam=f"T{i+1}-{j:02}"
            lang=j%2
            first,second=terms[lang]
            a=first[(j//2)%len(first)]
            b=second[(j//4)%len(second)]
            where=(setting,settingtr)[lang]
            # Eligibility comes from sampling design, independent of the ranking recipe.
            field=j<10 or 40<=j<50
            outcome=("no difference" if lang==0 else "fark yok") if j%10==1 else ("decrease" if lang==0 else "azalma")
            title=f"{a} · {b} · {where}" if field else (negative,hard,f"{a} — methods",f"{b} — history")[j%4]
            if i==2 and j==1:title="ISI ADASI · gece · sokak"
            record={"family":fam,"title":f"{title} · {j%10+1}","abstract":outcome if field and j!=2 else "",
                    "lang":("en","tr")[lang],"date":"" if j==2 else ("2025" if j%4==0 else "2026-12-01"),
                    "id":fam+"-v1","edition":"1","origins":(["broad","mirror"] if j%10<8 else [])+["specialist" if lang else "regional"],
                    "day":12 if j==9 else j%5,"study":fam}
            watch.append(record)
            if j<20:
                docs.append(record)
                roots.append(dict(record,id="root-"+fam,title="Field thread · "+title,origins=["forum" if j%2 else "news"]))
                for k in range(2):
                    comments.append({"id":f"reply-{fam}-{k}","parent":"root-"+fam,"work":fam if k else ""})
        for lang,original in enumerate((en,tr)):
            qid=f"{i+1}-"+("en","tr")[lang]
            questions.append({"id":qid,"original":original,"variants":terms,"split":"evaluation","rule":f"Comparative field observations for {setting}"})
            gold[qid]={"research":[f"T{i+1}-{j:02}" for j in range(10)],
                       "discussion":[f"T{i+1}-{j:02}" for j in range(10)]}
        questions.append({"id":f"{i+1}-dev","original":f"Pilot · {setting}","variants":terms,"split":"development","rule":"Pilot screening of methods and background"})
        gold[f"{i+1}-dev"]={"research":[f"T{i+1}-{j:02}" for j in range(10,20)]}
    extra=[dict(d,id=d["family"]+"-v2",edition="2",title=d['title']+" · revision") for d in docs[:12]]
    dup=[docs[j*5] for j in range(20)]
    for i in range(120):
        kind=("retracted","corrected","concern","reinstated","superseded")[i%5] if i<30 else ("new publication","older newly found","new edition","changed","deleted","revoked")[i%6]
        offset=(i%13)+1
        timeline.append({"id":docs[i]["family"],"kind":kind,"day":offset,"available":offset*24-1-i%22,"lag":i%72})
        for k in range(2): controls.append({"id":docs[i]["family"],"day":offset,"overlap":k})
    data={"field":docs+extra+dup,"watch":watch,"questions":questions,"roots":roots,"comments":comments,
          "artifacts":[{"id":docs[i]['family'],"version":1+i%2,"relation":"supplements"} for i in range(24)],
          "states":[{"cutoff":(date(2026,11,27)+timedelta(days=i)).isoformat(),"etag":f"state-{i}","failed":i==6,"truncated":i==9} for i in range(14)],
          "events":timeline,"non_events":controls}
    out.mkdir(parents=True,exist_ok=True)
    hashes={}
    for key,value in (("corpus",data),("judgments",gold)):
        b=(json.dumps(value,ensure_ascii=False,sort_keys=True,separators=(',',':'))+'\n').encode()
        (out/(key+".json")).write_bytes(b)
        hashes[key+".json"]=sha256(b).hexdigest()
    (out/"SHA256SUMS").write_text(''.join(f"{v}  {k}\n" for k,v in hashes.items()))

if __name__=="__main__":
    corpus(Path(argv[1]))

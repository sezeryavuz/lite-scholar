// SPDX-License-Identifier: Apache-2.0
// One document from stdin. No source path, inherited session or external I/O.
#include "isolation.h"
#include "fpdfview.h"
#include "fpdf_text.h"
#include "fpdf_edit.h"
#include "fpdf_doc.h"
#include "fpdf_attachment.h"

static int pos(int n,int dim){return n<0?0:n>dim?dim:n;}
// Keep each source character in extraction order. Mark characters for
// which PDFium cannot establish a usable mapping or paint operation.
// A painted object still needs fresh raster checks and human comparison.
#define UNMAPPED 0x01000000u
#define UNPAINTED 0x02000000u
static unsigned int character(FPDF_TEXTPAGE text,int i){
    unsigned int u=FPDFText_GetUnicode(text,i);
    if(u>0x10ffff)return UNMAPPED|0xfffd;
    // PDFium substitutes a control for some line-end hyphens. Preserve
    // this position as one soft hyphen only when PDFium labels it as such.
    if(u==2 && FPDFText_IsHyphen(text,i)==1)u=0xad;
    if(u=='\r'||u=='\n'||u=='\t'||u==' '||u==0xa0)return u;
    if(FPDFText_HasUnicodeMapError(text,i)!=0 || FPDFText_IsGenerated(text,i)!=0)
        u|=UNMAPPED;
    FPDF_PAGEOBJECT obj=FPDFText_GetTextObject(text,i);
    if(!obj)return u|UNPAINTED;
    int mode=FPDFTextObj_GetTextRenderMode(obj);
    if(mode<0||mode>FPDF_TEXTRENDERMODE_LAST)return u|UNPAINTED;
    unsigned int r,g,b,a;
    // Clipping can accompany painting. Clip-only and invisible text have
    // no fill or stroke. A transparent paint has no visible coverage.
    int paint=mode&3;
    if((paint==FPDF_TEXTRENDERMODE_FILL || paint==FPDF_TEXTRENDERMODE_FILL_STROKE) &&
        FPDFPageObj_GetFillColor(obj,&r,&g,&b,&a) && a>0)return u;
    if((paint==FPDF_TEXTRENDERMODE_STROKE || paint==FPDF_TEXTRENDERMODE_FILL_STROKE) &&
        FPDFPageObj_GetStrokeColor(obj,&r,&g,&b,&a) && a>0)return u;
    return u|UNPAINTED;
}
#define MAX_FILE (25*1024*1024)
int main(int argc,char **argv){
    if(argc!=2)return 1;
    int sibling=!strcmp(argv[1],"check-sibling");
    int check=!strcmp(argv[1],"check")||sibling;
    if(!check && (!*argv[1] || strlen(argv[1])>3 || strspn(argv[1],"0123456789")!=strlen(argv[1])))return 1;
    int selected=check?0:atoi(argv[1]);
    limit(RLIMIT_CPU,25);limit(RLIMIT_CORE,0);limit(RLIMIT_FSIZE,0);
#ifdef __linux__
    limit(RLIMIT_AS,512*1024*1024);
#else
    // The coordinator enforces the resident limit with proc_pidinfo on Darwin.
#endif
    FPDF_InitLibrary();
    FPDF_SetSandBoxPolicy(FPDF_POLICY_MACHINETIME_ACCESS,0);
    isolate();
    if(canaries())return 13;
    if(sibling){
        if(open("lite-sibling.canary",O_RDONLY)>=0 || (errno!=EPERM&&errno!=EACCES))return 26;
    }
    if(check){puts("PDFium containment active");return 0;}
    unsigned char *buf=malloc(MAX_FILE+1);
    if(!buf)return 15;
    size_t n=fread(buf,1,MAX_FILE+1,stdin);
    if(n<8||n>MAX_FILE||memcmp(buf,"%PDF-",5))return 16;
    FPDF_DOCUMENT d=FPDF_LoadMemDocument64(buf,n,NULL);
    if(!d||FPDFDoc_GetAttachmentCount(d)!=0)return 17;
    int count=FPDF_GetPageCount(d);
    if(count<1||count>200||selected<0||selected>count)return 18;
    emit("LSP4",4);number(count);
    // Fixed metadata allowlist, bounded UTF-16LE, never a path or action.
    const char *keys[]={"Title","Author","Keywords"};
    for(int k=0;k<3;k++){
        unsigned short value[1024]={0};
        unsigned long size=FPDF_GetMetaText(d,keys[k],value,sizeof(value));
        if(size>sizeof(value)||size%2)size=0;
        number(size);emit(value,size);
    }
    int total=0;
    for(int i=0;i<count;i++){
        if(selected && selected!=i+1)continue;
        FPDF_PAGE p=FPDF_LoadPage(d,i);if(!p)return 19;
        float w=FPDF_GetPageWidthF(p),h=FPDF_GetPageHeightF(p);
        if(!isfinite(w)||!isfinite(h)||w<1||h<1||w>14400||h>14400)return 20;
        float scale=fmin(2,2048/fmax(w,h));
        int width=ceil(w*scale),height=ceil(h*scale);
        number(i+1);number(width);number(height);
        unsigned short label[128]={0};
        unsigned long len=FPDF_GetPageLabel(d,i,label,sizeof(label));
        if(len>sizeof(label))return 21;
        number(len);emit(label,len);
        // Extract in page coordinates. Display rotation can reverse adjacent
        // PDF text objects (notably a sign and its value). Restore it before
        // any coordinate conversion or rendering. The buffer is never saved.
        int rotation=FPDFPage_GetRotation(p);
        if(rotation<0||rotation>3)return 22;
        number(rotation);
        if(rotation)FPDFPage_SetRotation(p,0);
        if(FPDFPage_GetRotation(p)!=0)return 22;
        FPDF_TEXTPAGE text=FPDFText_LoadPage(p);if(!text)return 22;
        if(rotation)FPDFPage_SetRotation(p,rotation);
        if(FPDFPage_GetRotation(p)!=rotation || FPDF_GetPageWidthF(p)!=w ||
           FPDF_GetPageHeightF(p)!=h)return 22;
        int chars=FPDFText_CountChars(text);
        if(chars<0||chars>250000||(total+=chars)>8388608)return 23;
        number(chars);
        for(int j=0;j<chars;j++){
            number(character(text,j));
            if(selected){
                double l=0,r=0,b=0,t=0;int x=0,y=0,x2=0,y2=0;
                if(FPDFText_GetCharBox(text,j,&l,&r,&b,&t)){
                    FPDF_PageToDevice(p,0,0,width,height,0,l,t,&x,&y);
                    FPDF_PageToDevice(p,0,0,width,height,0,r,b,&x2,&y2);
                }
                number(pos(x,width));number(pos(y,height));number(pos(x2,width));number(pos(y2,height));
            }
        }
        FPDFText_ClosePage(text);
        if(selected){
            FPDF_BITMAP image=FPDFBitmap_Create(width,height,0);if(!image)return 24;
            FPDFBitmap_FillRect(image,0,0,width,height,0xffffffff);
            FPDF_RenderPageBitmap(image,p,0,0,width,height,0,FPDF_REVERSE_BYTE_ORDER);
            if(FPDFBitmap_GetStride(image)!=4*width)return 25;
            emit(FPDFBitmap_GetBuffer(image),4*width*height);
            FPDFBitmap_Destroy(image);
        }
        FPDF_ClosePage(p);
    }
    FPDF_CloseDocument(d);FPDF_DestroyLibrary();free(buf);return fflush(stdout)!=0;
}

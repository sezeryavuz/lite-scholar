// SPDX-License-Identifier: Apache-2.0
// Read a single, already bounded, grayscale page. No general image decoder.
#include "../pdf/isolation.h"
#include <tesseract/capi.h>
int main(int argc,char **argv){
    if(argc!=4||(strcmp(argv[2],"eng")&&strcmp(argv[2],"tur")))return 1;
    limit(RLIMIT_CPU,25);limit(RLIMIT_CORE,0);limit(RLIMIT_FSIZE,0);
#ifdef __linux__
    limit(RLIMIT_AS,1024*1024*1024);
#endif
    TessBaseAPI *api=TessBaseAPICreate();
    if(!api||strcmp(TessVersion(),"5.5.5")||TessBaseAPIInit3(api,argv[1],argv[2]))return 2;
    isolate();
    if(canaries())return 3;
    if(!strcmp(argv[3],"check")){TessBaseAPIDelete(api);puts("OCR containment active");return 0;}
    unsigned int dims[2];
    if(fread(dims,4,2,stdin)!=2)return 4;
    unsigned int w=dims[0],h=dims[1];
    if(!w||w>4096||!h||h>4096)return 5;
    unsigned char *image=malloc(w*h);
    if(!image||fread(image,1,w*h,stdin)!=w*h)return 6;
    TessBaseAPISetImage(api,image,w,h,1,w);
    TessBaseAPISetSourceResolution(api,300);
    TessBaseAPISetPageSegMode(api,PSM_SINGLE_BLOCK);
    if(TessBaseAPIRecognize(api,NULL))return 7;
    TessResultIterator *ri=TessBaseAPIGetIterator(api);
    if(!ri)return 8;
    emit("LSO1",4);
    int count=0;
    do {
        int left,top,right,bottom;
        char *word=TessResultIteratorGetUTF8Text(ri,RIL_WORD);
        if(!word)continue;
        if(++count>20000||strlen(word)>4096)return 9;
        if(!TessPageIteratorBoundingBox(TessResultIteratorGetPageIterator(ri),RIL_WORD,&left,&top,&right,&bottom))return 10;
        number(strlen(word));emit(word,strlen(word));
        number(left);number(top);number(right);number(bottom);
        float score=TessResultIteratorConfidence(ri,RIL_WORD);
        number(score<0?0:score>100?100:score);
        TessDeleteText(word);
    }while(TessResultIteratorNext(ri,RIL_WORD));
    number(0);TessResultIteratorDelete(ri);TessBaseAPIDelete(api);free(image);
    return 0;
}

// SPDX-License-Identifier: Apache-2.0
// One document from stdin. No source path, inherited session or external I/O.
#include <errno.h>
#include <netinet/in.h>
#include <fcntl.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/socket.h>
#include <unistd.h>
#include "fpdfview.h"
#include "fpdf_text.h"
#include "fpdf_doc.h"
#include "fpdf_attachment.h"

#ifdef __APPLE__
#include <sandbox.h>
static void isolate(void) {
    char *error = NULL;
    if (sandbox_init("(version 1)(deny default (with no-log))",0,&error)) exit(11);
}
#elif defined(__linux__)
#include <linux/audit.h>
#include <linux/filter.h>
#include <linux/seccomp.h>
#include <stddef.h>
#include <sys/prctl.h>
#include <sys/syscall.h>
#if defined(__x86_64__)
#define ARCH AUDIT_ARCH_X86_64
#elif defined(__aarch64__)
#define ARCH AUDIT_ARCH_AARCH64
#else
#error unsupported architecture
#endif
#define ALLOW(n) BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,SYS_##n,0,1),BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_ALLOW)
static void isolate(void) {
    struct sock_filter rules[]={
        BPF_STMT(BPF_LD|BPF_W|BPF_ABS,offsetof(struct seccomp_data,arch)),
        BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,ARCH,1,0),
        BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_KILL_PROCESS),
        BPF_STMT(BPF_LD|BPF_W|BPF_ABS,offsetof(struct seccomp_data,nr)),
        ALLOW(read),ALLOW(write),ALLOW(close),ALLOW(exit),ALLOW(exit_group),
        ALLOW(mmap),ALLOW(mprotect),ALLOW(brk),ALLOW(munmap),ALLOW(mremap),
        ALLOW(madvise),ALLOW(futex),ALLOW(clock_gettime),ALLOW(getpid),
        ALLOW(rt_sigreturn),ALLOW(rt_sigprocmask),ALLOW(getrandom),
        BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_ERRNO|EPERM)
    };
    struct sock_fprog prog={sizeof(rules)/sizeof(rules[0]),rules};
    if(prctl(PR_SET_NO_NEW_PRIVS,1,0,0,0)||prctl(PR_SET_SECCOMP,SECCOMP_MODE_FILTER,&prog)) exit(11);
}
#else
#error no containment
#endif
static void limit(int key,rlim_t value){
    struct rlimit r={value,value}; if(setrlimit(key,&r)){fprintf(stderr,"limit %d: %d\n",key,errno);exit(12);}
}
static void emit(const void *data,size_t size){
    if(fwrite(data,1,size,stdout)!=size) exit(14);
}
static void number(uint32_t x){emit(&x,4);}
static int pos(int n,int dim){return n<0?0:n>dim?dim:n;}
#define MAX_FILE (25*1024*1024)
int main(int argc,char **argv){
    if(argc!=2)return 1;
    int check=!strcmp(argv[1],"check");
    int selected=atoi(argv[1]);
    limit(RLIMIT_CPU,25);limit(RLIMIT_CORE,0);limit(RLIMIT_FSIZE,0);
#ifdef __linux__
    limit(RLIMIT_AS,512*1024*1024);
#else
    // The coordinator enforces the resident limit with proc_pidinfo on Darwin.
#endif
    FPDF_InitLibrary();
    FPDF_SetSandBoxPolicy(FPDF_POLICY_MACHINETIME_ACCESS,0);
    isolate();
    if(open("/etc/hosts",O_RDONLY)>=0)return 31;
    if(open("forbidden",O_WRONLY|O_CREAT,0600)>=0)return 32;
    int sock=socket(AF_INET,SOCK_STREAM,0);
    if(sock>=0){
       struct sockaddr_in addr={.sin_family=AF_INET,.sin_port=htons(0),.sin_addr.s_addr=htonl(INADDR_LOOPBACK)};
       if(connect(sock,(struct sockaddr *)&addr,sizeof(addr))==0 || (errno!=EPERM&&errno!=EACCES))return 33;
       close(sock);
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
    emit("LSP1",4);number(count);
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
        FPDF_TEXTPAGE text=FPDFText_LoadPage(p);if(!text)return 22;
        int chars=FPDFText_CountChars(text);
        if(chars<0||chars>250000||(total+=chars)>8388608)return 23;
        number(chars);
        for(int j=0;j<chars;j++){
            unsigned int u=FPDFText_GetUnicode(text,j);number(u);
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

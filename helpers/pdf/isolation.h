// SPDX-License-Identifier: Apache-2.0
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
static int canaries(void){
    if(open("/etc/hosts",O_RDONLY)>=0)return 31;
    if(open("forbidden",O_WRONLY|O_CREAT,0600)>=0)return 32;
    int sock=socket(AF_INET,SOCK_STREAM,0);
    if(sock>=0){
       struct sockaddr_in addr={.sin_family=AF_INET,.sin_port=htons(0),.sin_addr.s_addr=htonl(INADDR_LOOPBACK)};
       if(connect(sock,(struct sockaddr *)&addr,sizeof(addr))==0 || (errno!=EPERM&&errno!=EACCES))return 33;
       close(sock);
    }
    return 0;
}

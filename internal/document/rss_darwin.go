package document

/*
#include <libproc.h>
#include <stdint.h>
static uint64_t resident(int pid){
 struct proc_taskinfo info={0};
 if(proc_pidinfo(pid,PROC_PIDTASKINFO,0,&info,sizeof(info))!=sizeof(info))return 0;
 return info.pti_resident_size;
}
*/
import "C"

func resident(pid int) uint64 { return uint64(C.resident(C.int(pid))) }

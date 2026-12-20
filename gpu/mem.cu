// Each launch owns a single fixed-size 16 MiB allocation. Other VRAM never
// supplies pointers or indexes. The CPU passes all addresses as scalar args.
typedef unsigned int U;
__device__ __forceinline__ U pattern(U j,U seed,U mode){
 U x=j^seed;
 x^=x>>16; x*=0x7feb352du; x^=x>>15; x*=0x846ca68bu; x^=x>>16;
 if(mode&2) x^=(j&1)?0xAAAAAAAAu:0x55555555u;
 if(mode&4) x=(j*0x01010101u)^seed;
 return (mode&1)? ~x:x;
}
extern "C" __global__ void sweep(volatile U *buf, U *result, U seed, U mode, U verify){
 U j=blockIdx.x*blockDim.x+threadIdx.x;
 for(;j<(1u<<22);j+=gridDim.x*blockDim.x){
  U pos=(mode&8) ? ((1u<<22)-1-j):j;
  U val=pattern(pos,seed,mode);
  if(verify==0){buf[pos]=val;continue;}
  U got=buf[pos];
  U delta=got^val;
  if(pos==0)result[3]=seed^0xa7ca32e1u;
  if(delta){
   atomicAdd(result,1u);
   atomicOr(result+1,delta);
   atomicOr(result+2,1u<<(pos>>18));
   atomicMin(result+4,pos);
  }
 }
}

.text
.global bindGoWorker
bindGoWorker:
    pushq %rdi
    call _zg_init
    popq %rdi
    leaq .Lworker(%rip), %rax
    movq %rax, (%rdi)
    movq $0, 8(%rdi)
    ret

# FinCore stack arguments: id, suspend code, suspend environment, result.
# ZeroGo receives id and a two-word closure in the SysV argument registers.
.Lworker:
    movq 8(%rsp), %rdi
    leaq .Lsuspend(%rip), %rsi
    leaq 16(%rsp), %rdx
    xorl %r10d, %r10d
    pushq %r15
    xorl %r15d, %r15d
    call Worker
    popq %r15
    movq %rax, 32(%rsp)
    ret

# R10 points to the borrowed FinCore closure on this fiber's stack.
.Lsuspend:
    pushq %r12
    movq 8(%r10), %r12
    call *(%r10)
    popq %r12
    ret

---- MODULE Signals ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES a,b,choose,dirty,mounted,frame,countAtDispose,writes
vars == <<a,b,choose,dirty,mounted,frame,countAtDispose,writes>>
Value == IF choose THEN a ELSE b
Inc(n) == IF n = 2 THEN 0 ELSE n + 1
Init ==
  /\ a = 0
  /\ b = 0
  /\ choose = TRUE
  /\ dirty = FALSE
  /\ mounted = TRUE
  /\ frame = <<0,0,0>>
  /\ writes = 0
  /\ countAtDispose = 0
SetA ==
  /\ a' = Inc(a)
  /\ dirty' = (dirty \/ (mounted /\ choose))
  /\ UNCHANGED <<b,choose,mounted,frame,countAtDispose,writes>>
SetB ==
  /\ b' = Inc(b)
  /\ dirty' = (dirty \/ (mounted /\ ~choose))
  /\ UNCHANGED <<a,choose,mounted,frame,countAtDispose,writes>>
Batch ==
  /\ a' = Inc(a)
  /\ b' = Inc(b)
  /\ dirty' = (dirty \/ mounted)
  /\ UNCHANGED <<choose,mounted,frame,countAtDispose,writes>>
Switch ==
  /\ choose' = ~choose
  /\ dirty' = (dirty \/ (mounted /\ Mode # 1))
  /\ UNCHANGED <<a,b,mounted,frame,countAtDispose,writes>>
Flush ==
  /\ dirty
  /\ (mounted \/ Mode = 3)
  /\ writes < 3
  /\ frame' = <<Value, IF Mode = 2 THEN 2*frame[1] ELSE 2*Value, 3*Value>>
  /\ dirty' = FALSE
  /\ writes' = writes + 1
  /\ UNCHANGED <<a,b,choose,mounted,countAtDispose>>
Dispose ==
  /\ mounted
  /\ mounted' = FALSE
  /\ countAtDispose' = writes
  /\ dirty' = IF Mode = 3 THEN dirty ELSE FALSE
  /\ UNCHANGED <<a,b,choose,frame,writes>>
Next == SetA \/ SetB \/ Batch \/ Switch \/ Flush \/ Dispose
Spec == Init /\ [][Next]_vars
Fresh == (mounted /\ ~dirty) => frame[1] = Value
Coherent == frame[2] = 2*frame[1] /\ frame[3] = 3*frame[1]
Disposed == ~mounted => writes = countAtDispose
====

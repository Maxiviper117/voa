---- MODULE Occlusion ----
EXTENDS Naturals, Sequences, FiniteSets
CONSTANT Mode
Pixels == 1..2
Layers == 1..3
Ops == [color: 0..1, alpha: 0..2, mask: SUBSET Pixels]
VARIABLES ops, index, kept, hidden, phase
vars == <<ops,index,kept,hidden,phase>>
Blend(d,o,p) == IF p \in o.mask THEN (d*(2-o.alpha)+o.color*o.alpha+1) \div 2 ELSE d
Paint(p) == Blend(Blend(Blend(0,ops[1],p),ops[2],p),ops[3],p)
Apply(d,i,p) == IF p \in kept[i] THEN Blend(d,ops[i],p) ELSE d
Culled(p) == IF Mode=2
  THEN Apply(Apply(Apply(0,3,p),2,p),1,p)
  ELSE Apply(Apply(Apply(0,1,p),2,p),3,p)
Init == /\ ops \in [Layers -> Ops] /\ index=3 /\ hidden={}
        /\ kept=[i \in Layers |-> {}] /\ phase="scan"
Scan == /\ phase="scan" /\ index>0
        /\ kept'=[kept EXCEPT ![index]=ops[index].mask \ hidden]
        /\ hidden'=IF (IF Mode=1 THEN ops[index].alpha>0 ELSE ops[index].alpha=2)
                    THEN hidden \cup ops[index].mask ELSE hidden
        /\ index'=index-1 /\ UNCHANGED <<ops,phase>>
Finish == /\ phase="scan" /\ index=0 /\ phase'="done"
          /\ UNCHANGED <<ops,index,kept,hidden>>
Next == Scan \/ Finish \/ (phase="done" /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == phase="done" => \A p \in Pixels: Culled(p)=Paint(p)
====

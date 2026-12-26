---- MODULE AndroidLimitedDelete ----
EXTENDS Naturals, Sequences, FiniteSets
CONSTANT Fault
VARIABLES doc, caret, anchor, pre, token, rev, draft, flight, depth, accepted, bad, step
vars == <<doc,caret,anchor,pre,token,rev,draft,flight,depth,accepted,bad,step>>
Empty == << >>
Sm(a,b) == IF a<b THEN a ELSE b
Lg(a,b) == IF a>b THEN a ELSE b
Units(t,a,b,mode) == Cardinality({i \in 1..Len(t): a<i /\ i<=b}) +
  (IF mode=1 THEN Cardinality({i \in 1..Len(t): a<i /\ i<=b /\ t[i]=2}) ELSE 0)
Left(t,lo,mode,n) == {i \in 0..lo: Units(t,i,lo,mode)=Sm(Units(t,0,lo,mode),n)}
Right(t,hi,mode,n) == {i \in hi..Len(t): Units(t,hi,i,mode)=Sm(Units(t,hi,Len(t),mode),n)}
Init == /\ doc= <<1,2,1,2,1>> /\ caret \in 1..4 /\ anchor \in 1..4 /\ pre \in BOOLEAN
        /\ token=1 /\ rev=1 /\ draft=Empty /\ flight=Empty /\ depth=0 /\ accepted=0 /\ bad=FALSE /\ step=0
Begin == /\ step<6 /\ depth=0 /\ draft=Empty /\ depth'=1 /\ step'=step+1
         /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,draft,flight,accepted,bad>>
Stage == /\ step<6 /\ draft=Empty
         /\ \E mode \in 1..2,b \in 0..3,a \in 0..3:
              draft'= <<mode,b,a,token>>
         /\ step'=step+1 /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,flight,depth,accepted,bad>>
Mixed == /\ step<6 /\ depth=1 /\ draft#Empty /\ Fault=5 /\ bad'=TRUE /\ step'=step+1
         /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,draft,flight,depth,accepted>>
End == /\ step<6 /\ depth=1 /\ depth'=0 /\ step'=step+1
       /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,draft,flight,accepted,bad>>
Send == /\ step<6 /\ depth=0 /\ draft#Empty /\ flight=Empty
        /\ flight'=Append(draft,rev) /\ draft'=Empty /\ step'=step+1
        /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,depth,accepted,bad>>
Focus == /\ step<6 /\ token'=token+1 /\ rev'=1 /\ accepted'=0 /\ draft'=Empty /\ depth'=0
         /\ step'=step+1 /\ UNCHANGED <<doc,caret,anchor,pre,flight,bad>>
Apply == /\ step<6 /\ flight#Empty
         /\ LET lo == Sm(caret,anchor) hi == Lg(caret,anchor)
                 L == Left(doc,lo,flight[1],flight[2])
                 R == Right(doc,hi,flight[1],flight[3])
                 exact == (flight[4]=token /\ flight[5]=rev)
                 valid == (L#{} /\ R#{})
            IN IF exact /\ valid THEN
               LET l == CHOOSE i \in L: TRUE
                   r == CHOOSE i \in R: TRUE
                   want == SubSeq(doc,1,l) \o SubSeq(doc,lo+1,hi) \o SubSeq(doc,r+1,Len(doc))
               IN /\ doc'=(IF Fault=2 THEN SubSeq(doc,1,l) \o SubSeq(doc,r+1,Len(doc)) ELSE want)
                  /\ caret'=caret-(lo-l) /\ anchor'=anchor-(lo-l)
                  /\ pre'=(IF Fault=3 THEN FALSE ELSE pre)
                  /\ rev'=rev+1 /\ token'=token /\ accepted'=(IF Fault=7 THEN rev+1 ELSE rev)
                  /\ draft'=draft /\ depth'=depth
                  /\ bad'=(bad \/ doc'#want \/ pre'#pre \/ accepted'#rev \/ Fault=8)
               ELSE /\ UNCHANGED <<doc,caret,anchor,pre>>
                    /\ token'=token+1 /\ rev'=1 /\ accepted'=0 /\ draft'=Empty /\ depth'=0
                    /\ bad'=(bad \/ (Fault=1 /\ exact /\ ~valid) \/ (Fault=4 /\ ~exact) \/ Fault=8)
         /\ flight'=(IF Fault=8 THEN flight ELSE Empty)
         /\ step'=step+1
Query == /\ step<6 /\ Fault=6 /\ bad'=TRUE /\ step'=step+1
         /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,draft,flight,depth,accepted>>
Wait == /\ step<6 /\ step'=step+1 /\ UNCHANGED <<doc,caret,anchor,pre,token,rev,draft,flight,depth,accepted,bad>>
Next == Begin \/ Stage \/ Mixed \/ End \/ Send \/ Focus \/ Apply \/ Query \/ Wait \/ (step=6 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ caret \in 0..Len(doc) /\ anchor \in 0..Len(doc) /\ Len(doc)<=5
====

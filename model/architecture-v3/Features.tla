---- MODULE Features ----
EXTENDS Naturals, Sequences
CONSTANT Mode
VARIABLES pe, live, child, mountgen, childmodel, parentmodel, inbox, budget, bad
vars == <<pe,live,child,mountgen,childmodel,parentmodel,inbox,budget,bad>>
Init ==
 /\ pe = 1
 /\ live = TRUE
 /\ child = <<TRUE,TRUE>>
 /\ mountgen = <<1,1>>
 /\ childmodel = <<0,0>>
 /\ parentmodel = 0
 /\ inbox = <<>>
 /\ budget = 0
 /\ bad = FALSE
MountChild(i) ==
 /\ live /\ ~child[i] /\ mountgen[i] < 2
 /\ child' = [child EXCEPT ![i] = TRUE]
 /\ mountgen' = [mountgen EXCEPT ![i] = @+1]
 /\ childmodel' = [childmodel EXCEPT ![i] = 0]
 /\ UNCHANGED <<pe,live,parentmodel,inbox,budget,bad>>
DisposeChild(i) ==
 /\ live /\ child[i]
 /\ child' = [child EXCEPT ![i] = FALSE]
 /\ UNCHANGED <<pe,live,mountgen,childmodel,parentmodel,inbox,budget,bad>>
DisposeParent ==
 /\ live
 /\ live' = FALSE
 /\ child' = <<FALSE,FALSE>>
 /\ UNCHANGED <<pe,mountgen,childmodel,parentmodel,inbox,budget,bad>>
MountParent ==
 /\ ~live /\ pe < 2
 /\ live' = TRUE
 /\ pe' = pe+1
 /\ child' = <<TRUE,TRUE>>
 /\ mountgen' = <<1,1>>
 /\ childmodel' = <<0,0>>
 /\ parentmodel' = 0
 /\ UNCHANGED <<inbox,budget,bad>>
SendChild(i) ==
 /\ live /\ child[i] /\ budget < 2
 /\ inbox' = Append(inbox,<<0,pe,i,mountgen[i]>>)
 /\ budget' = budget+1
 /\ UNCHANGED <<pe,live,child,mountgen,childmodel,parentmodel,bad>>
Dispatch ==
 /\ Len(inbox) > 0
 /\ LET e == Head(inbox)
        i == e[3]
        validChild == live /\ pe = e[2] /\ child[i] /\ mountgen[i] = e[4]
        acceptChild == CASE Mode = 1 -> live /\ child[i]
                         [] Mode = 2 -> live /\ child[i] /\ mountgen[i] = e[4]
                         [] OTHER -> validChild
        validParent == live /\ pe = e[2]
        acceptParent == IF Mode = 3 THEN live ELSE validParent
        target == IF Mode = 4 THEN 3-i ELSE i
    IN
      /\ bad' = (bad \/ (e[1] = 0 /\ acceptChild /\ (~validChild \/ target # i)) \/ (e[1] = 1 /\ acceptParent /\ ~validParent))
      /\ childmodel' = IF e[1] = 0 /\ acceptChild THEN [childmodel EXCEPT ![target] = @+1] ELSE childmodel
      /\ parentmodel' = IF e[1] = 1 /\ acceptParent THEN parentmodel+1 ELSE parentmodel
      /\ inbox' = IF e[1] = 0 /\ acceptChild THEN Append(Tail(inbox),<<1,pe,i,mountgen[i]>>) ELSE Tail(inbox)
 /\ UNCHANGED <<pe,live,child,mountgen,budget>>
Next == (\E i \in 1..2: MountChild(i) \/ DisposeChild(i) \/ SendChild(i)) \/ DisposeParent \/ MountParent \/ Dispatch
Spec == Init /\ [][Next]_vars
CorrectRouting == ~bad
Scoped == live \/ child = <<FALSE,FALSE>>
====

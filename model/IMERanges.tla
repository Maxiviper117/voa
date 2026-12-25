---- MODULE IMERanges ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES doc,caret,anchor,marked,generation,revision,writes,expectDoc,expectCaret,expectAnchor,expectMarked,expectWrites,steps
vars == <<doc,caret,anchor,marked,generation,revision,writes,expectDoc,expectCaret,expectAnchor,expectMarked,expectWrites,steps>>
(* Document 0 = A😀BC; 1 = AéBC; 2 = A😀BCé (selection-only bug);
   3 = Aé (union bug); 4 = 😀BC (explicit empty replacement of A).
   Mark references the astral scalar, not the cursor. *)
Init == /\ doc=0 /\ caret=4 /\ anchor=4 /\ marked=FALSE
        /\ generation=1 /\ revision=1 /\ writes=0 /\ steps=0
        /\ expectDoc=doc /\ expectCaret=caret /\ expectAnchor=anchor /\ expectMarked=marked /\ expectWrites=writes
Mark == /\ doc=0 /\ steps<5
        /\ \E current,allowed,boundary \in BOOLEAN:
              LET accepted == current /\ allowed /\ boundary
                  bad == (Mode=1 /\ current /\ allowed /\ ~boundary) \/ (Mode=2 /\ ~current /\ allowed /\ boundary)
              IN /\ marked'=(IF accepted \/ bad THEN TRUE ELSE marked)
                 /\ expectMarked'=(IF accepted THEN TRUE ELSE expectMarked)
                 /\ caret'=(IF Mode=3 /\ accepted THEN 2 ELSE caret)
                 /\ anchor'=(IF Mode=3 /\ accepted THEN 1 ELSE anchor)
                 /\ revision'=(IF accepted THEN revision+1 ELSE revision)
                 /\ steps'=steps+1
                 /\ UNCHANGED <<doc,generation,writes,expectDoc,expectCaret,expectAnchor,expectWrites>>
Select == /\ doc=0 /\ marked /\ steps<5
          /\ caret'=3 /\ anchor'=4 /\ expectCaret'=3 /\ expectAnchor'=4
          /\ marked'= (Mode#4) /\ expectMarked'=TRUE /\ revision'=revision+1 /\ steps'=steps+1
          /\ UNCHANGED <<doc,generation,writes,expectDoc,expectWrites>>
Commit == /\ doc=0 /\ marked /\ steps<5
          /\ \E current,approved,successorValid \in BOOLEAN:
               LET accepted == current /\ approved /\ successorValid
                   bad == (Mode=5 /\ current /\ approved /\ ~successorValid) \/
                          (Mode=6 /\ current /\ ~approved /\ successorValid) \/
                          (Mode=7 /\ ~current /\ approved /\ successorValid)
                   apply == accepted \/ bad
               IN /\ doc'=(IF apply THEN (IF Mode=8 THEN 2 ELSE IF Mode=9 THEN 3 ELSE 1) ELSE doc)
                  /\ caret'=(IF apply THEN 2 ELSE caret)
                  /\ anchor'=(IF apply THEN 2 ELSE anchor)
                  /\ marked'=(IF apply THEN FALSE ELSE marked)
                  /\ writes'=(IF apply THEN writes+1 ELSE writes)
                  /\ expectDoc'=(IF accepted THEN 1 ELSE expectDoc)
                  /\ expectCaret'=(IF accepted THEN 2 ELSE expectCaret)
                  /\ expectAnchor'=(IF accepted THEN 2 ELSE expectAnchor)
                  /\ expectMarked'=(IF accepted THEN FALSE ELSE expectMarked)
                  /\ expectWrites'=(IF accepted THEN expectWrites+1 ELSE expectWrites)
                  /\ revision'=(IF accepted THEN revision+1 ELSE revision)
                  /\ steps'=steps+1 /\ UNCHANGED generation
Explicit == /\ doc=0 /\ steps<5
            /\ doc'=4 /\ expectDoc'=4 /\ caret'=0 /\ expectCaret'=0 /\ anchor'=0 /\ expectAnchor'=0
            /\ marked'=FALSE /\ expectMarked'=FALSE /\ writes'=writes+1 /\ expectWrites'=expectWrites+1
            /\ revision'=revision+1 /\ steps'=steps+1 /\ UNCHANGED generation
Handoff == /\ steps<5 /\ generation'=generation+1 /\ revision'=1
           /\ marked'=FALSE /\ expectMarked'=FALSE /\ steps'=steps+1
           /\ UNCHANGED <<doc,caret,anchor,writes,expectDoc,expectCaret,expectAnchor,expectWrites>>
Next == Mark \/ Select \/ Commit \/ Explicit \/ Handoff \/ (steps=5 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ doc=expectDoc /\ caret=expectCaret /\ anchor=expectAnchor /\ marked=expectMarked /\ writes=expectWrites
====

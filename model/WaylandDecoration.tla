---- MODULE WaylandDecoration ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Slots == 1..3
VARIABLES desired, reserved, slot, busy, staged, acquired, displayed, commits, expected,
          pressed, closes, expectedCloses, bad
vars == <<desired,reserved,slot,busy,staged,acquired,displayed,commits,expected,
          pressed,closes,expectedCloses,bad>>
Init == /\ desired=1 /\ reserved=0 /\ slot=0 /\ busy={} /\ staged=0
        /\ acquired=FALSE /\ displayed=0 /\ commits=0 /\ expected=0
        /\ pressed=FALSE /\ closes=0 /\ expectedCloses=0 /\ bad=FALSE
Configure == /\ staged=0 /\ ~acquired /\ desired<3 /\ desired'=desired+1
             /\ pressed'=FALSE
             /\ UNCHANGED <<reserved,slot,busy,staged,acquired,displayed,commits,expected,closes,expectedCloses,bad>>
Reserve == /\ staged=0 /\ ~acquired
           /\ \E s \in Slots:
                /\ (s \notin busy \/ Mode=1)
                /\ reserved'=desired /\ slot'=s /\ bad'=(bad \/ (s \in busy))
           /\ UNCHANGED <<desired,busy,staged,acquired,displayed,commits,expected,pressed,closes,expectedCloses>>
Deferred == /\ staged=0 /\ ~acquired /\ reserved#0
            /\ IF Mode=2 THEN
                 /\ busy'=busy \cup {slot} /\ staged'=reserved /\ bad'=TRUE
               ELSE UNCHANGED <<busy,staged,bad>>
            /\ UNCHANGED <<desired,reserved,slot,acquired,displayed,commits,expected,pressed,closes,expectedCloses>>
Acquire == /\ staged=0 /\ ~acquired /\ reserved#0 /\ (reserved=desired \/ Mode=3)
           /\ acquired'=TRUE
           /\ UNCHANGED <<desired,reserved,slot,busy,staged,displayed,commits,expected,pressed,closes,expectedCloses,bad>>
Stage == /\ acquired /\ staged=0 /\ reserved#0
         /\ staged'=reserved /\ busy'=busy \cup {slot}
         /\ bad'=(bad \/ (reserved#desired) \/ (slot \in busy))
         /\ UNCHANGED <<desired,reserved,slot,acquired,displayed,commits,expected,pressed,closes,expectedCloses>>
Finish == /\ acquired /\ staged#0 /\ commits<3 /\ expected<3
          /\ \E ok \in BOOLEAN:
               /\ displayed'=IF ok THEN staged ELSE displayed
               /\ commits'=IF ok \/ Mode=4 THEN commits+1 ELSE commits
               /\ expected'=IF ok THEN expected+1 ELSE expected
               /\ busy'=IF ok THEN busy ELSE {}
          /\ acquired'=FALSE /\ staged'=0 /\ reserved'=0 /\ slot'=0
          /\ UNCHANGED <<desired,pressed,closes,expectedCloses,bad>>
Release == /\ \E s \in busy:
                /\ (staged=0 \/ s#slot)
                /\ busy'=busy \ {s}
           /\ UNCHANGED <<desired,reserved,slot,staged,acquired,displayed,commits,expected,pressed,closes,expectedCloses,bad>>
Press == /\ ~pressed /\ displayed#0 /\ closes<2
         /\ \E serial \in BOOLEAN:
               /\ pressed'=serial
               /\ closes'=IF Mode=5 /\ serial THEN closes+1 ELSE closes
         /\ UNCHANGED <<desired,reserved,slot,busy,staged,acquired,displayed,commits,expected,expectedCloses,bad>>
Cancel == /\ pressed /\ pressed'=FALSE
          /\ UNCHANGED <<desired,reserved,slot,busy,staged,acquired,displayed,commits,expected,closes,expectedCloses,bad>>
ButtonRelease == /\ pressed /\ closes<2 /\ expectedCloses<2
                 /\ \E inside \in BOOLEAN:
                        /\ closes'=IF inside THEN closes+1 ELSE closes
                        /\ expectedCloses'=IF inside THEN expectedCloses+1 ELSE expectedCloses
                 /\ pressed'=FALSE
                 /\ UNCHANGED <<desired,reserved,slot,busy,staged,acquired,displayed,commits,expected,bad>>
Next == Configure \/ Reserve \/ Deferred \/ Acquire \/ Stage \/ Finish \/ Release \/ Press \/ Cancel \/ ButtonRelease \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ commits=expected /\ closes=expectedCloses /\ (staged#0 => acquired)
====

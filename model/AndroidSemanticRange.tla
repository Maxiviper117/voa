---- MODULE AndroidSemanticRange ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES role, disabled, veto, value, visible, lastPublished, revision, snap, queued, pending, reference, clicks, refClicks, steps
vars == <<role,disabled,veto,value,visible,lastPublished,revision,snap,queued,pending,reference,clicks,refClicks,steps>>
Init == /\ role=0 /\ disabled=FALSE /\ veto=FALSE /\ value=1 /\ visible=1
        /\ lastPublished=1 /\ revision=1 /\ snap=1 /\ queued= << 0,0,0 >> /\ pending=FALSE
        /\ reference=1 /\ clicks=0 /\ refClicks=0 /\ steps=0
Valid(r,a,x) == IF r=2 THEN (a=1 /\ x<=2) \/ ((a=2 \/ a=3) /\ x=0)
                ELSE a=0 /\ x=0
SetValue(v,a,x) == IF a=1 THEN x ELSE IF a=2 THEN IF v<2 THEN v+1 ELSE 2
                  ELSE IF a=3 THEN IF v>0 THEN v-1 ELSE 0 ELSE v
Offer == /\ steps<6 /\ ~pending /\ snap=revision
         /\ \E a \in 0..4,x \in 0..3: /\ ((Valid(role,a,x) /\ ~disabled) \/ Mode=1)
                                      /\ queued'= << a,x,snap >>
         /\ pending'=TRUE /\ steps'=steps+1
         /\ UNCHANGED <<role,disabled,veto,value,visible,lastPublished,revision,snap,reference,clicks,refClicks>>
Apply == /\ steps<6 /\ pending
         /\ LET valid == Valid(role,queued[1],queued[2]) /\ ~disabled /\ ~veto /\ queued[3]=revision
                 allowed == valid \/ Mode=1 \/ (Mode=2 /\ veto) \/ (Mode=3 /\ queued[3]#revision)
            IN /\ value'=IF allowed /\ role=2 THEN SetValue(value,queued[1],queued[2]) ELSE value
               /\ reference'=IF valid /\ role=2 THEN SetValue(reference,queued[1],queued[2]) ELSE reference
               /\ clicks'=IF allowed /\ role#2 THEN clicks+1 ELSE clicks
               /\ refClicks'=IF valid /\ role#2 THEN refClicks+1 ELSE refClicks
               /\ visible'=IF Mode=4 /\ allowed THEN value' ELSE visible
               /\ revision'=IF allowed THEN revision+1 ELSE revision
         /\ pending'=FALSE /\ queued'= << 0,0,0 >> /\ steps'=steps+1
         /\ UNCHANGED <<role,disabled,veto,snap,lastPublished>>
Publish == /\ steps<6 /\ visible'=value /\ lastPublished'=value /\ snap'=revision /\ steps'=steps+1
           /\ UNCHANGED <<role,disabled,veto,value,revision,queued,pending,reference,clicks,refClicks>>
Other == /\ steps<6
         /\ role' \in 0..2 /\ disabled' \in BOOLEAN /\ veto' \in BOOLEAN
         /\ revision'=revision+1 /\ steps'=steps+1
         /\ UNCHANGED <<value,visible,lastPublished,snap,queued,pending,reference,clicks,refClicks>>
Next == Offer \/ Apply \/ Publish \/ Other \/ (steps=6 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ value=reference /\ clicks=refClicks /\ value<=2
           /\ (snap=revision => visible=value)
           /\ visible=lastPublished
====

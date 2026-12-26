---- MODULE AndroidSemanticChoices ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES check, choice, shownCheck, shownChoice, publishedCheck, publishedChoice,
          disabled, veto, rev, snap, queued, pending, refCheck, refChoice, applied, refApplied, steps
vars == <<check,choice,shownCheck,shownChoice,publishedCheck,publishedChoice,
          disabled,veto,rev,snap,queued,pending,refCheck,refChoice,applied,refApplied,steps>>
Init == /\ check=2 /\ choice=1 /\ shownCheck=2 /\ shownChoice=1
        /\ publishedCheck=2 /\ publishedChoice=1 /\ disabled=FALSE /\ veto=FALSE
        /\ rev=1 /\ snap=1 /\ queued= << 0,0 >> /\ pending=FALSE
        /\ refCheck=2 /\ refChoice=1 /\ applied=0 /\ refApplied=0 /\ steps=0
Eligible(target) == target=3 \/ (target \in 1..2 /\ target#choice)
Advance(c) == IF c=1 THEN 0 ELSE 1
Offer == /\ steps<7 /\ ~pending /\ snap=rev /\ ~disabled
         /\ \E target \in 1..4: /\ Eligible(target)
                                /\ queued'= << target,snap >>
         /\ pending'=TRUE /\ steps'=steps+1
         /\ UNCHANGED <<check,choice,shownCheck,shownChoice,publishedCheck,publishedChoice,
                         disabled,veto,rev,snap,refCheck,refChoice,applied,refApplied>>
Apply == /\ steps<7 /\ pending
         /\ LET target == queued[1]
                 valid == Eligible(target) /\ ~disabled /\ ~veto /\ queued[2]=rev
                 use == valid \/ (Mode=3 /\ queued[2]#rev) \/ (Mode=4 /\ veto)
            IN /\ check'=IF use /\ target=3 THEN (IF Mode=1 /\ check=2 THEN 0 ELSE Advance(check)) ELSE check
               /\ choice'=IF use /\ target#3 THEN (IF Mode=2 THEN 0 ELSE target) ELSE choice
               /\ refCheck'=IF valid /\ target=3 THEN Advance(refCheck) ELSE refCheck
               /\ refChoice'=IF valid /\ target#3 THEN target ELSE refChoice
               /\ applied'=IF use THEN applied+(IF Mode=6 /\ target=3 /\ check=2 THEN 2 ELSE 1) ELSE applied
               /\ refApplied'=IF valid THEN refApplied+1 ELSE refApplied
               /\ rev'=IF use THEN rev+1 ELSE rev
               /\ shownCheck'=IF Mode=5 /\ use THEN check' ELSE shownCheck
               /\ shownChoice'=IF Mode=5 /\ use THEN choice' ELSE shownChoice
         /\ pending'=FALSE /\ queued'= << 0,0 >> /\ steps'=steps+1
         /\ UNCHANGED <<publishedCheck,publishedChoice,disabled,veto,snap>>
Publish == /\ steps<7 /\ shownCheck'=check /\ shownChoice'=choice
           /\ publishedCheck'=check /\ publishedChoice'=choice /\ snap'=rev
           /\ steps'=steps+1
           /\ UNCHANGED <<check,choice,disabled,veto,rev,queued,pending,refCheck,refChoice,applied,refApplied>>
Other == /\ steps<7 /\ disabled' \in BOOLEAN /\ veto' \in BOOLEAN
         /\ rev'=rev+1 /\ steps'=steps+1
         /\ UNCHANGED <<check,choice,shownCheck,shownChoice,publishedCheck,publishedChoice,
                         snap,queued,pending,refCheck,refChoice,applied,refApplied>>
Next == Offer \/ Apply \/ Publish \/ Other \/ (steps=7 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ check=refCheck /\ choice=refChoice /\ applied=refApplied
           /\ check \in 0..2 /\ choice \in 1..2
           /\ shownCheck=publishedCheck /\ shownChoice=publishedChoice
           /\ (snap=rev => (shownCheck=check /\ shownChoice=choice))
====

---- MODULE AndroidSemanticSelect ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES opened, choice, generation, revision, snap, snapGen, shownOpen, shownChoice,
          publishedOpen, publishedChoice, queued, pending, disabled, veto, refOpen,
          refChoice, refGen, applied, refApplied, steps
vars == <<opened,choice,generation,revision,snap,snapGen,shownOpen,shownChoice,
          publishedOpen,publishedChoice,queued,pending,disabled,veto,refOpen,
          refChoice,refGen,applied,refApplied,steps>>
Init == /\ opened=FALSE /\ choice=1 /\ generation=1 /\ revision=1 /\ snap=1 /\ snapGen=1
        /\ shownOpen=FALSE /\ shownChoice=1 /\ publishedOpen=FALSE /\ publishedChoice=1
        /\ queued= << 0,0,0 >> /\ pending=FALSE /\ disabled=FALSE /\ veto=FALSE
        /\ refOpen=FALSE /\ refChoice=1 /\ refGen=1 /\ applied=0 /\ refApplied=0 /\ steps=0
Active(target) == IF opened THEN target \in 1..3 ELSE target=0
Allowed(target) == Active(target) /\ (target=3 \/ (~disabled /\ ~veto))
Offer == /\ steps<8 /\ ~pending /\ snap=revision /\ snapGen=generation
         /\ \E target \in 0..3: /\ (Active(target) \/ (Mode=4 /\ opened /\ target=0)) /\ (target=3 \/ ~disabled)
                                /\ queued'= << target,snap,snapGen >>
         /\ pending'=TRUE /\ steps'=steps+1
         /\ UNCHANGED <<opened,choice,generation,revision,snap,snapGen,shownOpen,shownChoice,
                         publishedOpen,publishedChoice,disabled,veto,refOpen,refChoice,refGen,applied,refApplied>>
Apply == /\ steps<8 /\ pending
         /\ LET target == queued[1]
                 valid == Allowed(target) /\ queued[2]=revision /\ queued[3]=generation
                 use == valid \/ (Mode=1 /\ queued[2]#revision) \/ (Mode=4 /\ opened /\ target=0)
                         \/ (Mode=7 /\ veto /\ target#3)
                 nextOpen == target=0
                 nextChoice == IF target \in 1..2 THEN target ELSE choice
            IN /\ opened'=IF use THEN (IF Mode=2 /\ target=choice THEN TRUE ELSE nextOpen) ELSE opened
               /\ choice'=IF use THEN (IF Mode=3 /\ target=3 THEN 3-choice ELSE nextChoice) ELSE choice
               /\ generation'=IF use THEN (IF Mode=6 THEN generation ELSE generation+1) ELSE generation
               /\ revision'=IF use THEN revision+1 ELSE revision
               /\ refOpen'=IF valid THEN nextOpen ELSE refOpen
               /\ refChoice'=IF valid THEN (IF target \in 1..2 THEN target ELSE refChoice) ELSE refChoice
               /\ refGen'=IF valid THEN refGen+1 ELSE refGen
               /\ applied'=IF use THEN applied+1 ELSE applied
               /\ refApplied'=IF valid THEN refApplied+1 ELSE refApplied
               /\ shownOpen'=IF Mode=5 /\ use THEN opened' ELSE shownOpen
               /\ shownChoice'=IF Mode=5 /\ use THEN choice' ELSE shownChoice
         /\ pending'=FALSE /\ queued'= << 0,0,0 >> /\ steps'=steps+1
         /\ UNCHANGED <<snap,snapGen,publishedOpen,publishedChoice,disabled,veto>>
Publish == /\ steps<8 /\ shownOpen'=opened /\ shownChoice'=choice
           /\ publishedOpen'=opened /\ publishedChoice'=choice /\ snap'=revision /\ snapGen'=generation
           /\ steps'=steps+1
           /\ UNCHANGED <<opened,choice,generation,revision,queued,pending,disabled,veto,refOpen,refChoice,refGen,applied,refApplied>>
Other == /\ steps<8 /\ disabled' \in BOOLEAN /\ veto' \in BOOLEAN
         /\ revision'=revision+1 /\ steps'=steps+1
         /\ UNCHANGED <<opened,choice,generation,snap,snapGen,shownOpen,shownChoice,publishedOpen,publishedChoice,
                         queued,pending,refOpen,refChoice,refGen,applied,refApplied>>
Retire == /\ steps<8 /\ opened
          /\ opened'=FALSE /\ refOpen'=FALSE /\ generation'=generation+1 /\ refGen'=refGen+1
          /\ revision'=revision+1 /\ steps'=steps+1
          /\ UNCHANGED <<choice,snap,snapGen,shownOpen,shownChoice,publishedOpen,publishedChoice,queued,pending,
                          disabled,veto,refChoice,applied,refApplied>>
Next == Offer \/ Apply \/ Publish \/ Other \/ Retire \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ opened=refOpen /\ choice=refChoice /\ generation=refGen /\ applied=refApplied
           /\ shownOpen=publishedOpen /\ shownChoice=publishedChoice
           /\ (snap=revision => (shownOpen=opened /\ shownChoice=choice /\ snapGen=generation))
====

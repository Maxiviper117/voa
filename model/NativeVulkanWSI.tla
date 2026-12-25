---- MODULE NativeVulkanWSI ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Slots == {1,2}
VARIABLES acquired, submitted, waiting, acquireFence, submitFence, presentFence, retiring, generation, steps, broken
vars == <<acquired,submitted,waiting,acquireFence,submitFence,presentFence,retiring,generation,steps,broken>>
Init == /\ acquired={} /\ submitted={} /\ waiting={}
        /\ acquireFence={} /\ submitFence={} /\ presentFence={}
        /\ retiring=FALSE /\ generation=1 /\ steps=0 /\ broken=FALSE
Ready(s) == /\ s\notin acquired /\ s\notin submitted /\ s\notin waiting
            /\ s\notin submitFence /\ s\notin presentFence
            /\ (s\notin acquireFence \/ Mode=2)
Acquire(s) == /\ steps<10 /\ ~retiring /\ Ready(s)
              /\ acquired'=acquired\cup{s} /\ acquireFence'=acquireFence\cup{s}
              /\ broken'=(broken \/ s\in acquireFence)
              /\ steps'=steps+1
              /\ UNCHANGED <<submitted,waiting,submitFence,presentFence,retiring,generation>>
OutOfDate(s) == /\ steps<10 /\ Ready(s) /\ ~retiring
                /\ submitFence'=(IF Mode=1 THEN submitFence\cup{s} ELSE submitFence)
                /\ broken'=(broken \/ Mode=1)
                /\ retiring'=TRUE /\ steps'=steps+1
                /\ UNCHANGED <<acquired,submitted,waiting,acquireFence,presentFence,generation>>
Submit(s) == /\ steps<10 /\ s\in acquired
             /\ acquired'=acquired\{s} /\ submitted'=submitted\cup{s}
             /\ submitFence'=submitFence\cup{s}
             /\ steps'=steps+1
             /\ UNCHANGED <<waiting,acquireFence,presentFence,retiring,generation,broken>>
Present(s) == /\ steps<10 /\ s\in submitted
              /\ submitted'=submitted\{s} /\ waiting'=waiting\cup{s}
              /\ presentFence'=presentFence\cup{s}
              /\ steps'=steps+1
              /\ UNCHANGED <<acquired,acquireFence,submitFence,retiring,generation,broken>>
AcquireDone(s) == /\ steps<10 /\ s\in acquireFence
                  /\ acquireFence'=acquireFence\{s} /\ steps'=steps+1
                  /\ UNCHANGED <<acquired,submitted,waiting,submitFence,presentFence,retiring,generation,broken>>
SubmitDone(s) == /\ steps<10 /\ s\in submitFence /\ s\notin submitted
                 /\ submitFence'=submitFence\{s}
                 /\ presentFence'=(IF Mode=3 THEN presentFence\{s} ELSE presentFence)
                 /\ broken'=(broken \/ (Mode=3 /\ s\in presentFence))
                 /\ steps'=steps+1
                 /\ UNCHANGED <<acquired,submitted,waiting,acquireFence,retiring,generation>>
PresentDone(s) == /\ steps<10 /\ s\in presentFence
                  /\ presentFence'=presentFence\{s} /\ waiting'=waiting\{s}
                  /\ steps'=steps+1
                  /\ UNCHANGED <<acquired,submitted,acquireFence,submitFence,retiring,generation,broken>>
Retire == /\ steps<10 /\ ~retiring /\ retiring'=TRUE /\ steps'=steps+1
          /\ UNCHANGED <<acquired,submitted,waiting,acquireFence,submitFence,presentFence,generation,broken>>
Busy == acquired\cup submitted\cup waiting\cup acquireFence\cup submitFence\cup presentFence
Recreate == /\ steps<10 /\ retiring /\ (Busy={} \/ Mode=4)
            /\ retiring'=FALSE /\ generation'=generation+1 /\ steps'=steps+1
            /\ broken'=(broken \/ Busy#{})
            /\ UNCHANGED <<acquired,submitted,waiting,acquireFence,submitFence,presentFence>>
Overwrite(s) == /\ steps<10 /\ s\in submitFence /\ Mode=5
                /\ broken'=TRUE /\ steps'=steps+1
                /\ UNCHANGED <<acquired,submitted,waiting,acquireFence,submitFence,presentFence,retiring,generation>>
Next == (\E s\in Slots:Acquire(s) \/ OutOfDate(s) \/ Submit(s) \/ Present(s) \/ AcquireDone(s) \/ SubmitDone(s) \/ PresentDone(s) \/ Overwrite(s))
        \/ Retire \/ Recreate \/ (steps=10 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~broken /\ waiting=presentFence
====

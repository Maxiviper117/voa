---- MODULE NativeIMEQueue ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES session, queued, target, sent, reply, actor, seen, fallback, step, bad
vars == <<session,queued,target,sent,reply,actor,seen,fallback,step,bad>>
Init == /\ session=1 /\ queued=0 /\ target=0 /\ sent=FALSE
        /\ reply=FALSE /\ actor=FALSE /\ seen=FALSE /\ fallback=0 /\ step=0 /\ bad=FALSE
Running == step<9
Queue == /\ Running /\ queued=0 /\ queued'=1 /\ target'=session
         /\ step'=step+1 /\ UNCHANGED <<session,sent,reply,actor,seen,fallback,bad>>
Forward == /\ Running /\ queued=1
           /\ ((~sent /\ ~actor) \/ Mode=1)
           /\ (target=session \/ Mode=2)
           /\ queued'=0 /\ sent'=TRUE /\ reply'=FALSE /\ seen'=FALSE
           /\ bad'=(bad \/ sent \/ actor \/ target#session)
           /\ step'=step+1 /\ UNCHANGED <<session,target,actor,fallback>>
Callback == /\ Running /\ sent /\ ~seen
            /\ actor'=TRUE /\ seen'=TRUE /\ step'=step+1
            /\ UNCHANGED <<session,queued,target,sent,reply,fallback,bad>>
Reply == /\ Running /\ sent /\ sent'=FALSE /\ reply'=TRUE
         /\ step'=step+1 /\ UNCHANGED <<session,queued,target,actor,seen,fallback,bad>>
Receipt == /\ Running /\ actor /\ actor'=FALSE
           /\ step'=step+1 /\ UNCHANGED <<session,queued,target,sent,reply,seen,fallback,bad>>
Focus == /\ Running /\ session'=session+1 /\ sent'=FALSE /\ actor'=FALSE /\ reply'=FALSE /\ seen'=FALSE
         /\ queued'=(IF Mode=2 THEN queued ELSE 0)
         /\ step'=step+1 /\ UNCHANGED <<target,fallback,bad>>
Timeout == /\ Running /\ (queued=1 \/ sent)
           /\ fallback'=fallback+queued+(IF Mode=3 /\ sent THEN 1 ELSE 0)
           /\ bad'=(bad \/ (Mode=3 /\ sent))
           /\ sent'=FALSE /\ queued'=0 /\ reply'=FALSE /\ seen'=FALSE
           /\ step'=step+1 /\ UNCHANGED <<session,target,actor>>
Next == Queue \/ Forward \/ Callback \/ Reply \/ Receipt \/ Focus \/ Timeout \/ (~Running /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~bad
====

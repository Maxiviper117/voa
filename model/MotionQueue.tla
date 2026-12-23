---- MODULE MotionQueue ----
EXTENDS Naturals, Sequences
CONSTANT Capacity
VARIABLES sent, inbox, replies, pending, applied, frame
vars == <<sent, inbox, replies, pending, applied, frame>>

Init == /\ sent = 0 /\ applied = 0 /\ pending = 0 /\ frame = 0
        /\ inbox = <<>> /\ replies = <<>>

\* A batch can include a complete press, move and release. The render
\* thread checks the outstanding count before draining native input.
Submit == /\ sent < 4 /\ pending < Capacity
          /\ sent' = sent + 1 /\ pending' = pending + 1
          /\ inbox' = Append(inbox, sent + 1)
          /\ UNCHANGED <<replies, applied, frame>>

\* Even an ignored batch produces one reply. The app may stall indefinitely.
Handle == /\ Len(inbox) > 0
          /\ replies' = Append(replies, Head(inbox))
          /\ inbox' = Tail(inbox)
          /\ UNCHANGED <<sent, pending, applied, frame>>

Apply == /\ Len(replies) > 0
         /\ applied' = Head(replies)
         /\ replies' = Tail(replies) /\ pending' = pending - 1
         /\ UNCHANGED <<sent, inbox, frame>>

Tick == /\ frame' = 1 - frame
        /\ UNCHANGED <<sent, inbox, replies, pending, applied>>

Next == Submit \/ Handle \/ Apply \/ Tick
Spec == Init /\ [][Next]_vars

Bounded == /\ pending = Len(inbox) + Len(replies)
           /\ pending <= Capacity
           /\ (pending < Capacity => Len(inbox) < Capacity)
           /\ (Len(inbox) > 0 => Len(replies) < Capacity)
Ordered == /\ applied + pending = sent
           /\ \A i \in 1..pending : (replies \o inbox)[i] = applied + i
====

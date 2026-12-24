---- MODULE GlyphAtlas ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Batches == 1..2
Flights == 1..2
VARIABLES gen, revision, prepared, submitted, remembered
vars == <<gen,revision,prepared,submitted,remembered>>
NoFlight == \A f \in Flights : submitted[f][1]=0
NoPrepared == \A b \in Batches : prepared[b]=0
Init == /\ gen=1 /\ revision=1
        /\ prepared=[b \in Batches |-> 0]
        /\ submitted=[f \in Flights |-> <<0,0>>]
        /\ remembered=0

Acquire(b) == /\ prepared[b]=0
              /\ prepared'=[prepared EXCEPT ![b]=gen]
              /\ UNCHANGED <<gen,revision,submitted,remembered>>
Remember(b) == /\ prepared[b]=gen /\ remembered'=gen
               /\ UNCHANGED <<gen,revision,prepared,submitted>>
PinRemembered(b) == /\ prepared[b]=0 /\ remembered#0
                    /\ (remembered=gen \/ Mode=4)
                    /\ prepared'=[prepared EXCEPT ![b]=remembered]
                    /\ UNCHANGED <<gen,revision,submitted,remembered>>
Insert(b) == /\ revision<3
             /\ (prepared[b]=0 \/ prepared[b]=gen)
             /\ (NoFlight \/ Mode=3)
             /\ revision'=revision+1
             /\ prepared'=[prepared EXCEPT ![b]=gen]
             /\ UNCHANGED <<gen,submitted,remembered>>
Submit(b,f) == /\ prepared[b]=gen /\ submitted[f][1]=0
               /\ submitted'=[submitted EXCEPT ![f]= <<gen,revision>>]
               /\ UNCHANGED <<gen,revision,prepared,remembered>>
Close(b) == /\ prepared[b]#0 /\ prepared'=[prepared EXCEPT ![b]=0]
            /\ UNCHANGED <<gen,revision,submitted,remembered>>
Complete(f) == /\ submitted[f][1]#0 /\ submitted'=[submitted EXCEPT ![f]= <<0,0>>]
               /\ UNCHANGED <<gen,revision,prepared,remembered>>
Evict == /\ gen<3
         /\ (NoPrepared \/ Mode=1)
         /\ (NoFlight \/ Mode=2)
         /\ gen'=gen+1 /\ revision'=1
         /\ UNCHANGED <<prepared,submitted,remembered>>
Next == (\E b \in Batches : Acquire(b) \/ Remember(b) \/ PinRemembered(b) \/ Insert(b) \/ Close(b))
        \/ (\E b \in Batches,f \in Flights:Submit(b,f))
        \/ (\E f \in Flights : Complete(f))
        \/ Evict
Spec == Init /\ [][Next]_vars
Safe == /\ \A b \in Batches : prepared[b]=0 \/ prepared[b]=gen
        /\ \A f \in Flights : submitted[f][1]=0 \/ submitted[f]= <<gen,revision>>
====

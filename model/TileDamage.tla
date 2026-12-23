---- MODULE TileDamage ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Tiles == 1..2
Positions == 0..2
VARIABLES back, front, shade, atlas, epoch, prior, image, clean, valid
vars == <<back, front, shade, atlas, epoch, prior, image, clean, valid>>
Key(t) == <<IF back=t THEN 1 ELSE 0,
            IF front=t THEN shade+1 ELSE 0, atlas, epoch>>
Paint(t) == IF front=t THEN shade+3+atlas ELSE IF back=t THEN 1+atlas ELSE 0
Init == /\ back=1 /\ front=2 /\ shade=0 /\ atlas=0 /\ epoch=0
        /\ prior=[t \in Tiles |-> <<0,0,0,0>>]
        /\ image=[t \in Tiles |-> 0] /\ clean=FALSE /\ valid=FALSE
Change ==
  \/ /\ \E p \in Positions: back'=p
     /\ UNCHANGED <<front,shade,atlas,epoch,prior,image,valid>> /\ clean'=FALSE
  \/ /\ \E p \in Positions: front'=p
     /\ UNCHANGED <<back,shade,atlas,epoch,prior,image,valid>> /\ clean'=FALSE
  \/ /\ shade'=1-shade /\ UNCHANGED <<back,front,atlas,epoch,prior,image,valid>> /\ clean'=FALSE
  \/ /\ atlas'=1-atlas /\ valid'=FALSE /\ UNCHANGED <<back,front,shade,epoch,prior,image>> /\ clean'=FALSE
  \/ /\ epoch'=1-epoch /\ valid'=FALSE /\ image'=[t \in Tiles |-> 99]
     /\ UNCHANGED <<back,front,shade,atlas,prior>> /\ clean'=FALSE
Dirty(t) ==
  ~valid \/ IF Mode=1 THEN /\ prior[t] # Key(t) /\ (back=t \/ front=t)
  ELSE IF Mode=2 THEN prior[t][1] # Key(t)[1]
  ELSE prior[t] # Key(t)
Render == /\ image'=[t \in Tiles |-> IF Dirty(t) THEN Paint(t) ELSE image[t]]
          /\ prior'=[t \in Tiles |-> IF Dirty(t) THEN Key(t) ELSE prior[t]]
          /\ clean'=TRUE /\ valid'=TRUE /\ UNCHANGED <<back,front,shade,atlas,epoch>>
FullRender == /\ image'=[t \in Tiles |-> Paint(t)]
              /\ prior'=[t \in Tiles |-> Key(t)]
              /\ clean'=TRUE /\ valid'=TRUE /\ UNCHANGED <<back,front,shade,atlas,epoch>>
Next == Change \/ Render \/ FullRender
Spec == Init /\ [][Next]_vars
Correct == clean => \A t \in Tiles: image[t]=Paint(t)
====

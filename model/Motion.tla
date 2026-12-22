---- MODULE Motion ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES alive, gen, queued, target, sample, velocity, valid, continuous
vars == <<alive,gen,queued,target,sample,velocity,valid,continuous>>
Init ==
 /\ alive = TRUE
 /\ gen = 0
 /\ queued = 3
 /\ target = 0
 /\ sample = 0
 /\ velocity = 0
 /\ valid = TRUE
 /\ continuous = TRUE
Schedule ==
 /\ alive
 /\ gen < 2
 /\ gen' = gen + 1
 /\ queued' = gen + 1
 /\ UNCHANGED <<alive,target,sample,velocity,valid,continuous>>
Retarget ==
 /\ alive
 /\ gen < 2
 /\ gen' = gen + 1
 /\ target' = 1-target
 /\ sample' = IF Mode = 3 THEN 1-sample ELSE sample
 /\ velocity' = velocity
 /\ continuous' = (sample'=sample /\ velocity'=velocity)
 /\ UNCHANGED <<alive,queued,valid>>
Fire ==
 /\ queued # 3
 /\ IF (alive /\ queued = gen) \/ (Mode = 1 /\ alive) \/ (Mode = 2 /\ ~alive /\ queued = gen)
    THEN /\ target' = 1-target
         /\ valid' = (alive /\ queued = gen)
    ELSE /\ UNCHANGED <<target,valid>>
 /\ queued' = 3
 /\ UNCHANGED <<alive,gen,sample,velocity,continuous>>
Tick ==
 /\ alive
 /\ sample' = target
 /\ velocity' = 1-velocity
 /\ UNCHANGED <<alive,gen,queued,target,valid,continuous>>
Dispose ==
 /\ alive
 /\ alive' = FALSE
 /\ UNCHANGED <<gen,queued,target,sample,velocity,valid,continuous>>
Next == Schedule \/ Retarget \/ Fire \/ Tick \/ Dispose
Spec == Init /\ [][Next]_vars
NoStaleOrDisposedWrite == valid
RetargetContinuity == continuous
====

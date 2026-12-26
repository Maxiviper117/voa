---- MODULE AndroidClipboard ----
EXTENDS Naturals
CONSTANT Fault
VARIABLES token, active, intent, nextID, job, taken, result, success, expectedJob, expectedResult, bad, steps
vars == <<token,active,intent,nextID,job,taken,result,success,expectedJob,expectedResult,bad,steps>>
Init == /\ token=1 /\ active=TRUE /\ intent=0 /\ nextID=0 /\ job=0 /\ taken=FALSE
        /\ result=0 /\ success=FALSE /\ expectedJob=0 /\ expectedResult=0 /\ bad=FALSE /\ steps=0
Admit == /\ steps<8 /\ active /\ intent=0 /\ job=0 /\ result=0
         /\ \E t \in 1..token: /\ (t=token \/ Fault=1) /\ intent'=t /\ bad'=(bad \/ t#token)
         /\ steps'=steps+1 /\ UNCHANGED <<token,active,nextID,job,taken,result,success,expectedJob,expectedResult>>
Request == /\ steps<8 /\ active /\ intent=token /\ job=0
           /\ nextID'=nextID+1 /\ job'=nextID+1 /\ expectedJob'=nextID+1 /\ taken'=FALSE /\ intent'=0
           /\ steps'=steps+1 /\ UNCHANGED <<token,active,result,success,expectedResult,bad>>
Take == /\ steps<8 /\ active /\ job#0 /\ (~taken \/ Fault=2)
        /\ taken'=TRUE /\ bad'=(bad \/ taken) /\ steps'=steps+1
        /\ UNCHANGED <<token,active,intent,nextID,job,result,success,expectedJob,expectedResult>>
Complete == /\ steps<8 /\ active /\ job#0 /\ taken
            /\ \E id \in 1..(nextID+1),ok \in BOOLEAN:
               /\ (id=job \/ Fault=3)
               /\ result'=id /\ expectedResult'=job /\ success'=ok
            /\ job'=0 /\ expectedJob'=0 /\ taken'=FALSE /\ steps'=steps+1
            /\ UNCHANGED <<token,active,intent,nextID,bad>>
Lose == /\ steps<8 /\ active
        /\ token'=token+1 /\ active'=FALSE /\ intent'=0
        /\ job'=(IF Fault=4 THEN job ELSE 0) /\ expectedJob'=0 /\ taken'=FALSE
        /\ result'=(IF job#0 THEN job ELSE result) /\ expectedResult'=(IF job#0 THEN job ELSE expectedResult)
        /\ success'=(IF job#0 THEN Fault=5 ELSE success)
        /\ bad'=(bad \/ (job#0 /\ Fault=5))
        /\ steps'=steps+1 /\ UNCHANGED nextID
Open == /\ steps<8 /\ ~active /\ active'=TRUE /\ steps'=steps+1
        /\ UNCHANGED <<token,intent,nextID,job,taken,result,success,expectedJob,expectedResult,bad>>
Poll == /\ steps<8 /\ active /\ result#0 /\ result'=0 /\ expectedResult'=0 /\ success'=FALSE /\ steps'=steps+1
        /\ UNCHANGED <<token,active,intent,nextID,job,taken,expectedJob,bad>>
Wait == /\ steps<8 /\ steps'=steps+1 /\ UNCHANGED <<token,active,intent,nextID,job,taken,result,success,expectedJob,expectedResult,bad>>
Next == Admit \/ Request \/ Take \/ Complete \/ Lose \/ Open \/ Poll \/ Wait \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ job=expectedJob /\ result=expectedResult /\ (intent=0 \/ intent=token)
====

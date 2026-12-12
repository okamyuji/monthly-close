---- MODULE Carry ----
EXTENDS Naturals, FiniteSets, Sequences
CONSTANTS N, M, MaxClose, Keep, Late
VARIABLES raw, loads, month, closings, shown
vars == <<raw, loads, month, closings, shown>>
Events == 1..N
Arrived == {r[1] : r \in raw}
Init == /\ raw = {} /\ loads = 0 /\ closings = <<>> /\ shown = <<>>
        /\ month \in [Events -> 1..M]
\* 1回の取り込みで、新しいイベントか再送のどちらも届き得る
Load == /\ loads < N + 1
        /\ \E S \in (SUBSET Events) \ {{}} : raw' = raw \cup {<<e, loads + 1>> : e \in S}
        /\ loads' = loads + 1 /\ UNCHANGED <<month, closings, shown>>
LoadsOf(e) == {r[2] : r \in {q \in raw : q[1] = e}}
\* イベントの届いた時点は、最初に届いた取り込み番号とする
Seen(e) == IF Keep = "first" THEN CHOOSE l \in LoadsOf(e) : \A k \in LoadsOf(e) : l <= k
                             ELSE CHOOSE l \in LoadsOf(e) : \A k \in LoadsOf(e) : l >= k
\* 締めcの対象になり得る行。その月以前の月の行で、締めた時点で届いていたもの
Covers(c, e) == /\ e \in Arrived /\ Seen(e) <= c.load
                /\ IF Late = "carry" THEN month[e] <= c.month ELSE month[e] = c.month
\* 各行は、対象になり得る締めのうち最初の1回だけで報告する
ReportedIn(k) == {e \in Events : /\ Covers(closings[k], e)
                                 /\ \A j \in 1..(k - 1) : ~Covers(closings[j], e)}
Close == /\ Len(closings) < MaxClose /\ loads > 0 /\ UNCHANGED <<raw, loads, month>>
         /\ \E m \in 1..M : /\ \A k \in 1..Len(closings) : closings[k].month < m
                            /\ closings' = Append(closings, [month |-> m, load |-> loads])
         /\ shown' = Append(shown, Cardinality(ReportedIn(Len(closings)))')
Next == Load \/ Close
Spec == Init /\ [][Next]_vars
Last == closings[Len(closings)]
\* 締めた報告額は、後から何が届いても変わらない
ReportStable == \A k \in 1..Len(closings) : shown[k] = Cardinality(ReportedIn(k))
\* 同じ行を2つの締めで報告しない
NoDouble == \A j, k \in 1..Len(closings) : j # k => ReportedIn(j) \cap ReportedIn(k) = {}
\* 最後の締めまでに届いた、その月以前の行は、どこかの締めで必ず報告する
NothingVanishes == Len(closings) > 0 =>
  \A e \in Arrived : (Seen(e) <= Last.load /\ month[e] <= Last.month) => \E k \in 1..Len(closings) : e \in ReportedIn(k)
====

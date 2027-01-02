package config

import "time"

// The values of the program. Each group is a section of assets/config/rules.ini, where each
// value has its unit and its explanation. Distances are in metres, altitudes in feet, speeds
// in knots: the unit of a field is the one the code works in, whatever the file uses.
var (
	Talk struct {
		Quiet             time.Duration
		Settled           time.Duration
		Answer            time.Duration
		Readback          time.Duration
		Undo              time.Duration
		EchoSure          time.Duration
		StrictEvery       time.Duration
		ClearanceReadback time.Duration
		Echo              time.Duration
		Silent            time.Duration
		Breath            time.Duration
		SideLife          time.Duration
		HandoffEvery      time.Duration
		AnswerIn          time.Duration
		MissedEvery       time.Duration
		Recall            time.Duration
		Recalled          int
		FixEvery          time.Duration
		FixTimes          int
	}
	Hearing struct {
		FarField    float64 `unit:"m"`
		FieldWeight float64 `unit:"m"`
		LessonDelay time.Duration
		LessonSure  int
		Lessons     int
		Common      int
		Sure        float64
		Heard       float64
	}
	Aid struct {
		Wait     time.Duration
		WordsMin int
		WordsMax int
		PerHour  int
		ReplyMax int
		WarnAt   time.Duration
		Agreed   int
	}
	Bridge struct {
		Lease    time.Duration
		TextMax  int
		Kept     int
		VoiceMax time.Duration
		Slow     time.Duration
		PressMax time.Duration
		KeyLag   time.Duration
		Classify time.Duration
	}
	Radio struct {
		FieldsHeard   float64 `unit:"m"`
		GroundFar     float64 `unit:"m"`
		NearTower     float64 `unit:"m"`
		SlipEvery     time.Duration
		SlipFix       time.Duration
		PresetLife    time.Duration
		PresetAnswer  time.Duration
		AlwaysHeard   float64 `unit:"m"`
		ReliefAround  float64 `unit:"m"`
		WeakEvery     time.Duration
		Around        float64 `unit:"m"`
		OtherMap      float64 `unit:"m"`
		LogEvery      time.Duration
		CheckEvery    time.Duration
		HeardFor      time.Duration
		AskLife       time.Duration
		SrsEvery      time.Duration
		SrsBusy       time.Duration
		SrsRead       time.Duration
		LuaFresh      time.Duration
		SrsFollow     time.Duration
		ClipsPoll     time.Duration
		ClipsWait     time.Duration
		WeakUnder     float64
		ReliefWeak    float64 `unit:"ft"`
		ReliefBlocked float64 `unit:"ft"`
		SameFreq      float64
		GuardNear     float64
		GuardClear    float64
		GuardShift    float64
		Apart         float64
		GroundShift   float64
		ApproachShift float64
		AtisShift     float64
	}
	Human struct {
		Unnoticed time.Duration
	}
	Circuit struct {
		AtPoint          float64 `unit:"m"`
		FinalCalled      float64 `unit:"m"`
		LowHeight        float64 `unit:"ft"`
		DeckBreak        float64 `unit:"ft"`
		DeckDownwind     float64 `unit:"ft"`
		InitialFar       float64 `unit:"m"`
		Overhead         float64 `unit:"m"`
		Far              float64 `unit:"m"`
		Final            float64 `unit:"m"`
		Reached          float64 `unit:"m"`
		Area             float64 `unit:"m"`
		JoinFrom         float64 `unit:"m"`
		Abeam            float64 `unit:"m"`
		StraightIn       float64 `unit:"m"`
		BaseJoin         float64 `unit:"m"`
		LandingCall      float64 `unit:"m"`
		ToTower          float64 `unit:"m"`
		OtherField       float64 `unit:"m"`
		OtherCloser      float64 `unit:"m"`
		OverPoint        float64 `unit:"m"`
		CloseIn          float64 `unit:"m"`
		DetourMargin     float64 `unit:"m"`
		PointReached     float64 `unit:"m"`
		ParkingFar       float64 `unit:"m"`
		DepartureHandoff float64 `unit:"m"`
		Gone             float64 `unit:"m"`
		ViaReached       float64 `unit:"m"`
		ViaPassed        float64 `unit:"m"`
		ViaEvery         time.Duration
	}
	Runway struct {
		KeepClear       float64 `unit:"m"`
		RollEnd         float64 `unit:"kt"`
		Stopping        float64 `unit:"kt"`
		RepairTime      time.Duration
		ReportLife      time.Duration
		ClearAfter      time.Duration
		GoAroundFrom    float64 `unit:"m"`
		GoAroundEvery   time.Duration
		WreckEdge       time.Duration
		WreckMiddle     time.Duration
		VehicleSeen     time.Duration
		DepartureAhead  float64 `unit:"m"`
		DepartureAside  float64 `unit:"m"`
		LineupWait      time.Duration
		ReadyWait       time.Duration
		AssumedFinal    float64 `unit:"m"`
		ShortestFinal   float64 `unit:"m"`
		LinedFrom       float64 `unit:"m"`
		WrongEvery      time.Duration
		AfterGoAround   time.Duration
		LastMoment      float64 `unit:"m"`
		IncursionEvery  time.Duration
		RollEvery       time.Duration
		LastCall        float64 `unit:"m"`
		LastBusy        float64 `unit:"m"`
		Long            float64 `unit:"m"`
		LastMomentUnder float64 `unit:"ft"`
		LastCallUnder   float64 `unit:"ft"`
		LineupTime      time.Duration
		LinedTo         float64 `unit:"m"`
		BusyFinal       float64 `unit:"m"`
	}
	Taxi struct {
		AfterTalk    time.Duration
		StrayAfter   time.Duration
		StrayEvery   time.Duration
		CrossEvery   time.Duration
		HoldGap      float64 `unit:"m"`
		Backtrack    float64 `unit:"m"`
		AxisBand     float64 `unit:"m"`
		CrossDetour  float64 `unit:"m"`
		AtHold       float64 `unit:"m"`
		AwayFromHold float64 `unit:"m"`
		RunwayHalf   float64 `unit:"m"`
		RunwayLeft   float64 `unit:"m"`
		CrossNear    float64 `unit:"m"`
	}
	Procedures struct {
		CircuitLow  int     `unit:"ft"`
		CircuitHigh int     `unit:"ft"`
		TailMax     float64 `unit:"kt"`
		PointFar    float64 `unit:"m"`
		Most        int
		Ways        int
	}
	Slots struct {
		AskStartup  time.Duration
		Late        time.Duration
		Gap         time.Duration
		Wake        time.Duration
		Keep        time.Duration
		Shift       time.Duration
		TaxiTime    time.Duration
		TaxiShort   time.Duration
		ArrivalFrom time.Duration
		ArrivalTo   time.Duration
		AskTaxi     time.Duration
	}
	Spacing struct {
		ClearedAhead      float64 `unit:"m"`
		ShortestTurn      float64 `unit:"m"`
		Opposite          float64 `unit:"m"`
		Listed            float64 `unit:"m"`
		Formation         float64 `unit:"m"`
		FormationBreak    float64 `unit:"m"`
		Watched           float64 `unit:"m"`
		InSight           time.Duration
		AlertMiss         float64 `unit:"m"`
		AlertEvery        time.Duration
		AdvisoryMiss      float64 `unit:"m"`
		AdvisoryEvery     time.Duration
		EscapeCheck       float64 `unit:"m"`
		LookAhead         float64 `unit:"m"`
		MatesSince        time.Duration
		Close             float64 `unit:"m"`
		Medium            float64 `unit:"m"`
		FormationTime     time.Duration
		MateRange         float64 `unit:"m"`
		JoinTime          time.Duration
		JoinRange         float64 `unit:"m"`
		WakeAhead         float64 `unit:"m"`
		WakeAside         float64 `unit:"m"`
		CatchingUp        float64 `unit:"m"`
		SlowEvery         time.Duration
		TooClose          float64 `unit:"m"`
		Squeezed          float64 `unit:"m"`
		FormationSpeed    float64 `unit:"kt"`
		FormationTrack    float64 `unit:"deg"`
		FormationAltitude float64 `unit:"ft"`
		AlertTime         float64 `unit:"s"`
		AlertAltitude     float64 `unit:"ft"`
		AdvisoryTime      float64 `unit:"s"`
		AdvisoryAltitude  float64 `unit:"ft"`
	}
	Vectors struct {
		AfterMissed   time.Duration
		LandSidePast  float64 `unit:"m"`
		LandSideShort float64 `unit:"m"`
		LandSideAside float64 `unit:"m"`
		LongFinal     float64 `unit:"m"`
		AlreadyFinal  float64 `unit:"m"`
		NearestTurn   float64 `unit:"m"`
		CallAt3       float64 `unit:"m"`
		LongCall      float64 `unit:"m"`
		BaseLength    float64 `unit:"m"`
		TurnLead      float64 `unit:"m"`
		InterceptFrom float64 `unit:"m"`
		InterceptTo   float64 `unit:"m"`
		OnCourse      float64 `unit:"m"`
		DownwindLong  float64 `unit:"m"`
		DownwindShort float64 `unit:"m"`
		FarAway       float64 `unit:"m"`
		OffsetMin     float64 `unit:"m"`
		OffsetMax     float64 `unit:"m"`
		HeadingEvery  time.Duration
	}
	Approach struct {
		RadarFix       float64 `unit:"m"`
		TalkdownFrom   float64 `unit:"m"`
		MissedCourse   float64 `unit:"m"`
		OffCourse      float64 `unit:"m"`
		ClimbOut       time.Duration
		AngleBase      float64 `unit:"m"`
		OnCourseEvery  time.Duration
		TalkPause      time.Duration
		ClearGap       float64 `unit:"m"`
		AfterClearance time.Duration
		DescentSoon    float64 `unit:"m"`
		DescentWarn    float64 `unit:"m"`
		AxisFrom       float64 `unit:"m"`
		AxisTo         float64 `unit:"m"`
		HoldOffset     float64 `unit:"m"`
		AxisBase       float64 `unit:"m"`
		Glide          float64 `unit:"deg"`
	}
	Enroute struct {
		BorderEvery     time.Duration
		BorderAhead     float64 `unit:"s"`
		BorderClimb     float64 `unit:"s"`
		BorderHeld      time.Duration
		EnterWithin     time.Duration
		CeilingEvery    time.Duration
		ArrivalFrom     float64 `unit:"m"`
		ArrivalEvery    time.Duration
		TransitionEvery time.Duration
		TransitionRange float64 `unit:"m"`
		OtherField      float64 `unit:"m"`
	}
	Transponder struct {
		FirstCheck time.Duration
		Fresh      time.Duration
		IdentWait  time.Duration
		IdentEvery time.Duration
		CheckAfter time.Duration
		Again      time.Duration
		VfrHigh    float64 `unit:"ft"`
	}
	Terrain struct {
		Behind           float64 `unit:"m"`
		Ahead            float64 `unit:"m"`
		Aside            float64 `unit:"m"`
		Final            float64 `unit:"m"`
		FinalMin         float64 `unit:"m"`
		FinalAside       float64 `unit:"m"`
		Downwind         float64 `unit:"m"`
		Around           float64 `unit:"m"`
		SafeRadius       float64 `unit:"m"`
		NoAlert          float64 `unit:"m"`
		AfterTalk        time.Duration
		AlertEvery       time.Duration
		TransitionRadius float64 `unit:"m"`
		VectorBehind     float64 `unit:"m"`
		VectorAhead      float64 `unit:"m"`
		VectorAside      float64 `unit:"m"`
		InterceptFrom    float64 `unit:"m"`
		InterceptTo      float64 `unit:"m"`
		InterceptAside   float64 `unit:"m"`
		GlideAside       float64 `unit:"m"`
		Margin           float64 `unit:"ft"`
		AlertSpeed       float64 `unit:"kt"`
		AlertAside       float64 `unit:"m"`
		AlertUnder       float64 `unit:"ft"`
		VectorHeight     float64 `unit:"ft"`
		InterceptHeight  float64 `unit:"ft"`
		GlideMargin      float64 `unit:"ft"`
	}
	Weather struct {
		Case3Visibility   float64 `unit:"m"`
		VfrVisibility     float64 `unit:"m"`
		VfrCeiling        int     `unit:"ft"`
		SpecialVisibility float64 `unit:"m"`
		SpecialCeiling    int     `unit:"ft"`
		BlueVisibility    float64 `unit:"m"`
		BlueCeiling       int     `unit:"ft"`
		WhiteVisibility   float64 `unit:"m"`
		WhiteCeiling      int     `unit:"ft"`
		GreenVisibility   float64 `unit:"m"`
		GreenCeiling      int     `unit:"ft"`
		YellowVisibility  float64 `unit:"m"`
		YellowCeiling     int     `unit:"ft"`
		AmberVisibility   float64 `unit:"m"`
		AmberCeiling      int     `unit:"ft"`
		Case3Ceiling      float64 `unit:"ft"`
		Case1Ceiling      float64 `unit:"ft"`
		DayFrom           int
		DayTo             int
	}
	Guard struct {
		GearFresh         time.Duration
		GearFrom          float64 `unit:"m"`
		GearGoAround      float64 `unit:"m"`
		GearGoAroundEvery time.Duration
		GearEvery         time.Duration
		GearDown          float64
		GearUp            float64
		GearGoAroundUnder float64 `unit:"ft"`
	}
	Nordo struct {
		Left      float64 `unit:"m"`
		Back      float64 `unit:"m"`
		Light     float64 `unit:"m"`
		RockTime  time.Duration
		RockRange float64 `unit:"m"`
		SilentFor time.Duration
	}
	Carrier struct {
		PushWait        time.Duration
		ControlArea     float64 `unit:"m"`
		Pattern         float64 `unit:"m"`
		PushMargin      time.Duration
		NearestAim      float64 `unit:"m"`
		SeeMe           float64 `unit:"m"`
		SeeMeEvery      time.Duration
		BallFrom        float64 `unit:"m"`
		BallTo          float64 `unit:"m"`
		BallEvery       time.Duration
		GrooveWidth     float64 `unit:"m"`
		BolterTurn      float64 `unit:"m"`
		BolterEvery     time.Duration
		BolterBack      float64 `unit:"m"`
		BolterBackEvery time.Duration
		VisualAt        float64 `unit:"m"`
		TalkdownFrom    float64 `unit:"m"`
		TalkdownQuiet   time.Duration
		PassFrom        float64 `unit:"m"`
		PassGap         time.Duration
		PassMiddle      float64 `unit:"m"`
		PassClose       float64 `unit:"m"`
		Glide           float64 `unit:"deg"`
	}
	Tanker struct {
		Every    time.Duration
		Contact  float64 `unit:"m"`
		Near     float64 `unit:"m"`
		EveryFar time.Duration
		Refresh  time.Duration
		PassGap  time.Duration
		Hold     float64 `unit:"s"`
	}
	Awacs struct {
		GroupWidth    float64 `unit:"m"`
		TargetWithin  float64 `unit:"m"`
		NearTroops    float64 `unit:"m"`
		TargetSeen    time.Duration
		Radar         float64 `unit:"m"`
		DeclareAhead  float64 `unit:"m"`
		DeclareWithin float64 `unit:"m"`
		DeclareNear   float64 `unit:"m"`
		Threat        float64 `unit:"m"`
		SameTarget    float64 `unit:"m"`
		ColdThreat    float64 `unit:"m"`
		ThreatEvery   time.Duration
	}
	Intercept struct {
		Max            float64 `unit:"m"`
		BogeyStern     float64 `unit:"m"`
		SternAim       float64 `unit:"m"`
		Merged         float64 `unit:"m"`
		Separated      float64 `unit:"m"`
		SeparatedAfter time.Duration
		LostAfter      time.Duration
		FadedFar       float64 `unit:"m"`
		TurnedEvery    time.Duration
		EveryFar       time.Duration
		Mid            float64 `unit:"m"`
		EveryMid       time.Duration
		Near           float64 `unit:"m"`
		EveryNear      time.Duration
		Identify       float64 `unit:"m"`
		Resume         float64 `unit:"m"`
	}
	Codes struct {
		Wait  time.Duration
		Good  time.Duration
		Mute  time.Duration
		Tries int
	}
	Strike struct {
		FarTarget      float64 `unit:"m"`
		AimedTarget    float64 `unit:"m"`
		SpotEvery      time.Duration
		IntruderEvery  time.Duration
		RtbThreat      float64 `unit:"m"`
		OverSurvivor   float64 `unit:"m"`
		ShortestFlight time.Duration
		LongestFlight  time.Duration
		ScoreFar       float64 `unit:"m"`
		ScoreZone      float64 `unit:"m"`
		Shack          float64 `unit:"m"`
	}
	Raid struct {
		Gap              time.Duration
		EscortAhead      time.Duration
		SuppressionAhead time.Duration
		AtHold           float64 `unit:"m"`
		SpeedEvery       time.Duration
		SpeedUntil       float64 `unit:"m"`
		InsideEvery      time.Duration
		AheadEvery       time.Duration
		Passed           float64 `unit:"m"`
		RouteMargin      float64 `unit:"m"`
		RouteMarginMax   float64 `unit:"m"`
		RouteCell        float64 `unit:"m"`
		Cruise           float64 `unit:"kt"`
	}
	Tasks struct {
		FerryFrom    float64 `unit:"m"`
		FerryTo      float64 `unit:"m"`
		RescueTo     float64 `unit:"m"`
		VipFrom      float64 `unit:"m"`
		VipTo        float64 `unit:"m"`
		OfferLife    time.Duration
		FirstOffer   time.Duration
		AfterTalk    time.Duration
		NoFoe        float64 `unit:"m"`
		OfferEvery   time.Duration
		Overfly      float64 `unit:"m"`
		NextOffer    time.Duration
		Boarding     time.Duration
		OrbitNear    float64 `unit:"m"`
		OrbitTime    time.Duration
		OrbitLost    float64 `unit:"m"`
		OrbitUnder   float64 `unit:"ft"`
		OverflyUnder float64 `unit:"ft"`
	}
	Information struct {
		Around   float64 `unit:"m"`
		Altitude float64 `unit:"ft"`
		Listed   int
	}
	Sectors struct {
		Most      int
		Corners   int
		Name      int
		Smallest  float64 `unit:"m"`
		Largest   float64 `unit:"m"`
		FromField float64 `unit:"m"`
		Highest   int     `unit:"ft"`
		Freqs     int
		LowFreq   float64
		HighFreq  float64
	}
	Zones struct {
		LeaveTime      time.Duration
		SecondEvery    time.Duration
		InterceptEvery time.Duration
		AheadEvery     time.Duration
	}
	Ambiance struct {
		ForgetAircraft time.Duration
		Around         float64 `unit:"m"`
		ShortFinal     float64 `unit:"m"`
		FinalCall      float64 `unit:"m"`
		FinalCallEnd   float64 `unit:"m"`
		ParkedAfter    time.Duration
		ToTower        float64 `unit:"m"`
		PatternWithin  float64 `unit:"m"`
		LeaveArea      float64 `unit:"m"`
		ArrivalFrom    float64 `unit:"m"`
		ArrivalTo      float64 `unit:"m"`
		TalkLife       time.Duration
		PlayerTalking  time.Duration
		ApproachAnswer time.Duration
		PlayerArriving float64 `unit:"m"`
		HoldLife       time.Duration
		OrderEvery     time.Duration
		HoldBefore     float64 `unit:"m"`
	}
	Surprises struct {
		AfterEmergency time.Duration
		ShortFinal     float64 `unit:"m"`
		AfterTalk      time.Duration
		Around         float64 `unit:"m"`
		RealTraffic    float64 `unit:"m"`
		DivertMax      float64 `unit:"m"`
		FieldShut      time.Duration
		MaydayIn       time.Duration
	}
	Coach struct {
		HandoffLife time.Duration
		BoatWithin  float64 `unit:"m"`
		PushSoon    time.Duration
		VeryFar     float64 `unit:"m"`
		FarLeaving  float64 `unit:"m"`
		HintAfter   time.Duration
		BoatInitial float64 `unit:"m"`
	}
	Tracks struct {
		Every         time.Duration
		History       time.Duration
		JustLanded    time.Duration
		Final         float64 `unit:"m"`
		BaseAhead     float64 `unit:"m"`
		BaseAside     float64 `unit:"m"`
		DownwindPast  float64 `unit:"m"`
		DownwindAhead float64 `unit:"m"`
		DownwindAside float64 `unit:"m"`
		TurnMin       float64 `unit:"m"`
		Frozen        time.Duration
		OwnLost       time.Duration
		OwnForget     time.Duration
		ShipForget    time.Duration
		Forget        time.Duration
		Flying        float64 `unit:"kt"`
		GroundUnder   float64 `unit:"ft"`
		TouchAside    float64 `unit:"m"`
		TouchTrack    float64 `unit:"deg"`
		PatternTop    float64 `unit:"ft"`
		FinalPast     float64 `unit:"m"`
		FinalBase     float64 `unit:"m"`
		FinalSlope    float64
		FinalTrack    float64 `unit:"deg"`
		DownwindTrack float64 `unit:"deg"`
		DownwindMin   float64 `unit:"m"`
		EtaSpeed      float64 `unit:"kt"`
	}
	Maps struct {
		SameSpot float64 `unit:"m"`
		Edge     float64 `unit:"m"`
	}
	Workload struct {
		Pause     float64 `unit:"s"`
		ReactGood float64 `unit:"s"`
		ReactBad  float64 `unit:"s"`
		GapGood   float64
		GapBad    float64
		MissBad   float64
		RateBad   float64
	}
	Logbook struct {
		Pass    float64
		Entries int
		Days    int
	}
	Review struct {
		DefectAround  float64 `unit:"m"`
		RecordNear    float64 `unit:"m"`
		RecordFar     float64 `unit:"m"`
		PositionFresh time.Duration
		RerunFirst    time.Duration
		RerunEvery    time.Duration
		AnswerMargin  time.Duration
		FlightGap     time.Duration
		CircuitWithin float64 `unit:"m"`
		LeftCircuit   float64 `unit:"m"`
		FinalWithin   float64 `unit:"m"`
		FlushEvery    time.Duration
		TrailEvery    time.Duration
		MateEvery     time.Duration
		ParkedEvery   time.Duration
		Flights       int
		TrailPoints   int
		Mates         int
	}
	Crew struct {
		ChecklistLife time.Duration
		DebriefAir    time.Duration
		DebriefStop   time.Duration
		FinalFrom     float64 `unit:"m"`
		FinalFull     float64 `unit:"m"`
		AxisFrom      float64 `unit:"m"`
		ReadBackWait  time.Duration
		ReadBackSoon  time.Duration
		SameEvery     time.Duration
		FreqEvery     time.Duration
		ChiefSame     time.Duration
		ChiefEvery    time.Duration
		ShooterFresh  time.Duration
		ScoreGap      time.Duration
		ScoreEvery    time.Duration
		ScoreMin      time.Duration
	}
	Wingmates struct {
		AskEvery     time.Duration
		SendEvery    time.Duration
		MissileFrom  float64 `unit:"m"`
		MissileBreak float64 `unit:"m"`
		MissileGone  time.Duration
	}
	Chat struct {
		Fresh time.Duration
		Every time.Duration
		Quiet time.Duration
		Pause time.Duration
	}
	Exercises struct {
		Departure time.Duration
		Circuit   time.Duration
		Arrival   time.Duration
		Approach  time.Duration
		Clearance time.Duration
		Awacs     time.Duration
		Strike    time.Duration
		Emergency time.Duration
		Carrier   time.Duration
	}
	Campaign struct {
		Live      time.Duration
		LostAfter time.Duration
		UpFor     time.Duration
		Landed    time.Duration
		AtField   float64 `unit:"m"`
		Briefing  time.Duration
		GoneAfter time.Duration
		Around    float64 `unit:"m"`
	}
	Mission struct {
		FarFromField float64 `unit:"m"`
		TrafficField float64 `unit:"m"`
	}
	Party struct {
		PlanLife   time.Duration
		DayAhead   time.Duration
		CardsEvery time.Duration
		Members    int
		Attempts   int
	}
	Multi struct {
		NoTalk         time.Duration
		BeatMargin     time.Duration
		Forget         time.Duration
		SamePilot      time.Duration
		EngineLife     time.Duration
		AircraftFresh  time.Duration
		AircraftForget time.Duration
		Pause          time.Duration
		Silent         time.Duration
		Next           time.Duration
		MissedEvery    time.Duration
		AtisGap        time.Duration
	}
	Subtitles struct {
		Light        time.Duration
		Short        time.Duration
		Extra        time.Duration
		OverlayFresh time.Duration
		Crew         time.Duration
		Hint         time.Duration
		AfterNote    time.Duration
		AfterVoice   time.Duration
	}
	Dcs struct {
		RightFresh   time.Duration
		ReadAgain    time.Duration
		MissionFresh time.Duration
		FieldEvery   time.Duration
		Live         time.Duration
		LinkEvery    time.Duration
	}
	Panel struct {
		Settle     time.Duration
		Every      time.Duration
		NoteFor    time.Duration
		BoardPages int
	}
	Tacview struct {
		Retry    time.Duration
		Stable   time.Duration
		RetryMax time.Duration
		Connect  time.Duration
		Hello    time.Duration
		Silence  time.Duration
		Every    time.Duration
	}
	Srs struct {
		LinkBeat   time.Duration
		LinkDead   time.Duration
		LinkWait   time.Duration
		GroupKeep  time.Duration
		GroupBeat  time.Duration
		Frame      time.Duration
		VoiceEnd   time.Duration
		BusyMax    time.Duration
		BusyPoll   time.Duration
		SenderWait time.Duration
		SenderPoll time.Duration
		Ahead      time.Duration
		Write      time.Duration
		Retry      time.Duration
		RetryMax   time.Duration
		Stable     time.Duration
		Connect    time.Duration
		VoicePing  time.Duration
		Resend     time.Duration
		ReadAgain  time.Duration
		Search     time.Duration
		Voices     int
	}
	Sound struct {
		MicPoll    time.Duration
		PlayMargin time.Duration
		Poll       time.Duration
		JoySettle  time.Duration
	}
	Voice struct {
		Retire     time.Duration
		KeyTail    time.Duration
		KeyPoll    time.Duration
		Recordings int
		TuneFrom   int
		WeakSound  float64
	}
	Window struct {
		RestartWait time.Duration
		QuitWait    time.Duration
		KeyWait     time.Duration
		KeyMax      time.Duration
		KeyPoll     time.Duration
		StartRetry  time.Duration
		Other       time.Duration
		OtherFor    time.Duration
		ReadHeader  time.Duration
		Read        time.Duration
		Write       time.Duration
		Idle        time.Duration
		Tick        time.Duration
		HeadingLine float64 `unit:"m"`
	}
	Phone struct {
		Read  time.Duration
		Write time.Duration
	}
	Online struct {
		Forecast time.Duration
		Request  time.Duration
		Download time.Duration
		PackList time.Duration
		Answer   time.Duration
	}
	Update struct {
		Settled time.Duration
		Retry   time.Duration
		Every   time.Duration
	}
	Reports struct {
		MissedFresh time.Duration
		PressFresh  time.Duration
		CommonEvery time.Duration
		CommonOff   time.Duration
		CommonRetry time.Duration
		CrashLines  int
		Flights     int
		Phrases     int
	}
	Files struct {
		MoveMax   time.Duration
		MoveRetry time.Duration
	}
	Closing struct {
		Step time.Duration
		Work time.Duration
		Save time.Duration
	}
	Ports struct {
		Window   int
		FromDcs  int
		ToDcs    int
		Phone    int
		Srs      int
		SrsState int
		Tacview  int
	}
)

// groups are the sections of the file.
func groups() map[string]any {
	return map[string]any{
		"talk":        &Talk,
		"hearing":     &Hearing,
		"aid":         &Aid,
		"bridge":      &Bridge,
		"radio":       &Radio,
		"human":       &Human,
		"circuit":     &Circuit,
		"runway":      &Runway,
		"taxi":        &Taxi,
		"procedures":  &Procedures,
		"slots":       &Slots,
		"spacing":     &Spacing,
		"vectors":     &Vectors,
		"approach":    &Approach,
		"enroute":     &Enroute,
		"transponder": &Transponder,
		"terrain":     &Terrain,
		"weather":     &Weather,
		"guard":       &Guard,
		"nordo":       &Nordo,
		"carrier":     &Carrier,
		"tanker":      &Tanker,
		"awacs":       &Awacs,
		"intercept":   &Intercept,
		"codes":       &Codes,
		"strike":      &Strike,
		"raid":        &Raid,
		"tasks":       &Tasks,
		"information": &Information,
		"sectors":     &Sectors,
		"zones":       &Zones,
		"ambiance":    &Ambiance,
		"surprises":   &Surprises,
		"coach":       &Coach,
		"tracks":      &Tracks,
		"maps":        &Maps,
		"workload":    &Workload,
		"logbook":     &Logbook,
		"review":      &Review,
		"crew":        &Crew,
		"wingmates":   &Wingmates,
		"chat":        &Chat,
		"exercises":   &Exercises,
		"campaign":    &Campaign,
		"mission":     &Mission,
		"party":       &Party,
		"multi":       &Multi,
		"subtitles":   &Subtitles,
		"dcs":         &Dcs,
		"panel":       &Panel,
		"tacview":     &Tacview,
		"srs":         &Srs,
		"sound":       &Sound,
		"voice":       &Voice,
		"window":      &Window,
		"phone":       &Phone,
		"online":      &Online,
		"update":      &Update,
		"reports":     &Reports,
		"files":       &Files,
		"ports":       &Ports,
		"closing":     &Closing,
	}
}

# Ogma, changelog

## 0.52.0 — 01/01/2027

- New: ATC compares each value you read back: heading, side of the turn, altitude or level, QNH, frequency, code and holding point. It says the wrong one again until it is right.
- New: it corrects you if you mix up clearances, such as "cleared for takeoff" after "line up and wait".
- Removed: the right-click on the map of the window, which asked for a time on target. The wheel still zooms, and a raid is requested by radio.

## 0.51.0 — 01/01/2027

- New: Ogma understands the way real pilots speak better, from 2,800 real radio messages, from the United States, Europe and Australia: "looking for lower", "are we cleared to land", "how far is Kobuleti", "we need the fire trucks".
- Fixed: "going down to 11000" started a distress call, and "hold short of runway 31", a mere readback, gave the line-up.
- Fixed: losing an engine or asking about another airfield was misunderstood without the exact words.
- Fixed: a number said digit by digit just before your callsign lost its last digit. "Runway three one, Nomad 1-1" became runway 3, and ATC corrected you for nothing.
- Fixed: many readbacks were taken for a new request. ATC now stays silent when you read back correctly, even late, in another order or with "goodbye". A wrong transponder code is corrected.
- Fixed: when you leave flight information or control, you keep your VFR code. ATC no longer gives another one at each goodbye.
- Fixed: after the landing, ATC gives the exit taxiway and the ground frequency, even if a touch-and-go was planned. "Speed under control" asks for them too.
- New: "say again squawk" gives your code again, "request pattern altitude" the circuit altitude, "request direct downwind" a direct join on downwind.
- Fixed: "request 5 miles initial" got the break approved at once, and "full stop" after a touch-and-go clearance had no effect.

## 0.50.1 — 01/01/2027

- Fixed: "Create the mission" did nothing after "Use the real current weather" with a clear sky. A hidden setting out of range no longer blocks the button, and a visible one is reported beside it.
- Fixed: with "Continuous traffic", DCS showed a script error when the mission started, and no aircraft appeared. Missions made before this version must be created again.
- Fixed: on the military self-announce frequency, Ogma answered "no carrier visible". It had given this frequency to the carrier, because it was in the presets of the mission.
- New: "Areas of the whole map", below the airfield frequencies and on the phone: civil and military controls, flight information and self-announce of each country, with their frequencies.

## 0.50.0 — 01/01/2027

- New: thirty more requests to ATC, taken from the documentation of IVAO France: TACAN, VOR, NDB or RNAV approaches, circling, direct route, heading, weather avoidance, special VFR, formation departures, alpha scramble, work in an area. The list is in the guide.
- New: the airfield colour, from blue to red, from the visibility and the ceiling. "Say airfield colour".
- Fixed: an engine failure exercise was taken for a real emergency, and a transponder failure was given a new code.

## 0.49.1 — 01/01/2027

- Improved: the server indicator has a different colour, drawing and verdict for each case. Three boxes show whom ATC sees: you, your friends, the other aircraft.

## 0.49.0 — 01/01/2027

- New: a military self-announce frequency for each country, on every map. Between pilots, without a controller: Ogma does not answer on it. The list is in "Frequencies and radios".
- Improved: the server indicator says plainly what ATC sees: every aircraft, only you, you and your friends, or nobody. You know whether it can keep you apart from the others. It is also in the in-game window and on the phone.
- Fixed: after a change of airfield, the JTAC guided you to a place without a target. The last position given by the AWACS and the range scores are corrected too.

## 0.48.0 — 01/01/2027

- Fixed: since 0.41.0, ATC no longer saw the other aircraft, vehicles and weapons received through the DCS link. It sees them again.
- New: the controller announces the change of zone about two minutes before you leave theirs, with the next station and its frequency. For countries, drawn zones and their altitude limits.
- Fixed: this change was announced after the border, and sometimes on the next controller's frequency, so it was never heard.
- New: the flight information service (FIS), to fly visually without being controlled. It announces another aircraft only if there is a conflict, or gives positions when you ask. "Request flight information service".
- New: an editor to draw your own zones on a map, with a name, frequencies, floor, ceiling and type of control: civil, military, flight information or no-fly zone. In "Airfield, runway and zones".
- Your zones can be given to a friend with "Share settings".
- Fixed: several freezes and crashes, mostly with SRS and among friends. Ogma saves the flight before closing.
- Improved: aircraft, helicopters and airfields checked against the DCS files. Pressure units, ILS, beacons, missing runways and runway crossings corrected.
- Ogma is now free software, under the GPL-3.0 licence or later.

## 0.47.1 — 28/12/2026

- Changed: the in-game Ogma window stays closed when DCS starts, even if it was open last time. Your shortcut opens it, Ctrl + Shift + O by default.

## 0.47.0 — 28/12/2026

- New: multicrew. In Shared and Friends only modes, players in the same aircraft form a single flight, with one callsign, one flight plan and one slot. C-130J, F-14, F-15E, Apache, Chinook and the others.
- New: anyone can talk. One makes the request, another reads back, and ATC follows the same conversation. If one changes aircraft, the other keeps it.
- Fixed: in the back seat, your own aircraft could be reported as another one when Tacview named it after your crewmate.

## 0.46.0 — 28/12/2026

- New: a campaign, in "School and exercises". Missions follow one another, and each result changes the next: enemy strength, departure airfield, remaining aircraft and front line.
- New: four kinds of missions: airfield defence, patrol, attack on a column and change of airfield. Alone or up to eight players, on three levels.
- New: the AWACS gives the campaign mission and announces when the objective is met. After landing, ATC sums up the flight. Ogma proposes the result from what it saw, and you confirm it.

## 0.45.0 — 28/12/2026

- New: in-flight surprises, unticked by default. Another aircraft declares distress, the runway is blocked for a few minutes, or the field closes and you must divert. You set how often in "Control realism".
- Surprises are invented and exist only on the radio. Never on short final or takeoff, and they vanish as soon as you declare an emergency or minimum fuel.
- New: a squadron page, in "Sharing and updates". Everyone's qualifications, scores and last attempts, on one page. A card is copied and pasted, without account or server. Among friends, cards can be exchanged automatically if everyone ticks the box.
- Fixed: with the runway closed, answering "holding" or "I'll wait" gave "say your position". ATC now tells you to wait and calls you back.

## 0.44.0 — 28/12/2026

- New: AI aircraft talk to ATC according to what they are really doing, each on the right frequency: taxi with ground, departure and final with tower, arrival and leaving the zone with approach. Tune your radio to a position to hear them.
- New: these exchanges also exist in Shared mode and among friends. Every player tuned to the frequency hears them, and ATC pauses as soon as one of them calls.
- New: "Use the real current weather" in the mission creator. Wind, clouds, pressure and temperature at the departure field, free and without an account. Without Internet, your settings stay as they are.
- Improved: if ATC speaks French, the other aircraft speak French too.

## 0.43.0 — 28/12/2026

- New: a first-launch assistant. Language, voices, microphone, key, DCS link, then a radio check without starting DCS.
- New: "Why ATC does not answer", in the menu. Ogma follows your last transmission, from microphone to answer, and gives the most likely cause and the fix.
- New: the mission creator prepares a mission to host on a private server, alone or up to eight, with a different aircraft per player and the steps to follow.
- New: "Continuous traffic" in the mission creator. Aircraft depart and arrive endlessly, so you can fly as long as you like.

## 0.42.0 — 28/12/2026

- New: Ogma learns from your phrases. When it does not understand, say it another way or answer "affirm" to its question: it remembers the words it heard. View, correct or turn off in the new "Learning" menu.
- New: a shared phrase list, re-read every day from GitHub. You can suggest yours: Ogma prepares the GitHub page, you check the text and publish it yourself. Nothing is sent on its own.
- Improved: about thirty more phrases are understood, such as "off the deck", "going visual" or "returning to base".

## 0.41.1 — 28/12/2026

- New: "Airfield frequencies" also offers the departure airfield and the nearest airfield. The choice follows your flight.
- Fixed: the Ogma window in DCS now shows the airfield chosen in Ogma.
- Changed: at the holding point, ATC asks for "ready for line-up". "Ready for departure" is said once lined up, and the takeoff clearance follows. Both are still understood at the holding point.

## 0.41.0 — 28/12/2026

- New: an Ogma window in DCS. Ctrl + Shift + O opens it in flight: station, last message, what to say, frequencies, and buttons to talk to ATC or report a problem. Nothing is changed in the DCS folder.
- New: "Start Ogma with DCS", a box to tick in the "Display in DCS" menu.
- Close DCS and start it again once to load the window.

## 0.40.0 — 28/12/2026

- New: a logbook in the debriefing, with four qualifications: VFR, IFR, carrier, refuelling. It fills in by itself from your flights in DCS.
- New: detailed taxi routes at 73 more airfields: Nevada, Sinai, Iraq, Afghanistan, South Atlantic and Syria. These are real-world taxiways from OpenStreetMap: a name may differ from the signs in DCS.
- New: departure and arrival slots, in Shared mode and with friends, as soon as two players use the same airfield. Say "say my slot" or "request new slot". Turn them off in "Control realism".
- Fixed: some landings were not graded in the debriefing when the aircraft touched down near the threshold.

## 0.39.0 — 28/12/2026

- New: "Create a mission" in the "School and exercises" menu. You choose the map, airfields, aircraft, weather, traffic, opponents, AWACS, tanker, carrier, a range or a no-fly zone. Ogma writes the mission for DCS.
- Seven exercises fill in the settings in one click: VFR, IFR, carrier, refuelling, intercept, range, night flight.
- The briefing gives the frequencies, and the aircraft's radio channels are already filled with Ogma's.
- The Iraq map is missing: its parking numbers are not published.

## 0.38.0 — 28/12/2026

- New: say "Ogma, note that" in flight to report a fault. Ogma keeps the latest messages, your position and your remark. Also in writing, in the "Report a fault" menu, and from the phone.
- New: a single-file report, to send if you wish. It contains no names, nicknames, addresses, codes or voice.
- New: your DCS flights are recorded on your PC, then replayed by each new version. Debriefing shows what is better or less well understood.
- Fixed: after an in-trail departure, ATC could issue traffic alerts to the leader about their own wingmen.
- Fixed: "three ships" was not understood right after a misheard callsign.

## 0.37.0 — 28/12/2026

- New: the window and the guide are also available in English, German, Spanish and Chinese. The list is at the top of the window. On first launch, Ogma uses the Windows language.
- The GitHub page is available in the same languages.
- ATC does not change: English, or French as an option. The radio phrases in the guide stay in English.
- Translations made by an AI, not proofread by native speakers.

## 0.36.0 — 28/12/2026

- New: "Airfield frequencies", at the top of the home page. Choose any airfield to see its frequencies, runways and beacons. ATC keeps following your aircraft.
- New: "Kneeboard pages" writes one page per chosen airfield, 40 at most. Your list is kept.
- New: a button deletes the pages written by Ogma. Other kneeboard files are left alone.
- Writing new pages replaces the old ones.

## 0.35.0 — 28/12/2026

- New: ATC follows the DCS taxi charts at 211 airfields in Syria, Germany, Kola and the Persian Gulf: holding point and taxiways by name, runway crossings cleared one at a time.
- New: 71 more airfields, including Nevatim, Hatzerim, Palmachim, Aleppo, Konya, Diyarbakir, Tempelhof, Cologne, Bodo, Tromso and Sharjah. Ogma knows 473.
- New: 56 ILS and missing parallel runways. Runways and altitudes realigned with DCS; runways that do not exist have been removed.
- ATC understands "how far is the field", "what is my altitude", "what number am I", "is the runway clear", "request opposite runway" and about twenty other phrases.
- "Good morning" or "checking in" is no longer taken for a takeoff request, and "I'm on fire" or "I have an emergency" is treated as an emergency.
- Fixed: saying "ready" before crossing a runway gave you the line-up clearance.
- Fixed: cutting across the centreline of a parallel runway to join your own triggered an alert.
- Fixed: "takeoff cancelled" and ground guidance could forget the runway number.
- Fixed: on the ground, a distant airfield on the same frequency could answer.
- Tested: 2469 simulated flights, every airfield and every runway direction. Nothing has been tried in DCS yet.

## 0.34.5 — 27/12/2026

- Removed: drawing zones on the map. Zones already drawn, or received from a friend, no longer have any effect.
- New: Ogma reads restricted zones and ranges from the DCS mission, with their real outline. It recognises them by their name: "No fly", "NFZ", "Restricted", "Range"…
- The "Use the mission's zones" option is in "Airfield, runway and zones", with the list of recognised zones.
- Right-clicking the map is now only used to choose a strike target.

Good to know
- Restart DCS once so that Ogma reads the zones.

## 0.34.4 — 27/12/2026

- Fixed: "version published without a verifiable program". The one-click update no longer depends on a file added by hand on GitHub. The program is still checked before it is installed.
- A new version is shown at the top right as soon as Ogma opens, with a button to install it.
- If the search or the installation fails, Ogma says why and gives the direct link.

Good to know
- With an older version, replace Ogma.exe by hand one last time.

## 0.34.3 — 27/12/2026

- In Friends only and Shared modes, the most recent Ogma takes control. Before, a friend still on an old version could keep control, with its faults. Ogma also shows who needs to update.
- Fixed: in Friends only mode, every ATC message was spoken twice.
- Fixed: "traffic on the runway" caused by your companions stopped next to you. "Three ships" is understood as a flight of three.
- New: if ATC sees an aircraft stopped on an empty runway, answer "runway is clear". It believes you and gives you the runway.
- An aircraft that DCS leaves frozen in mid-air no longer counts as traffic.
- Fixed: the copilot set to "Stays silent" still called the altimeter setting at transition.

## 0.34.2 — 27/12/2026

- Fixed: "no station on 118.800" at Ramat David. This airfield is on both the Syria and Sinai maps, with different frequencies, and Ogma could pick the wrong one. With friends, the Ogma in control could also place a friend there. 23 airfields are in this case: Syria, Sinai, Iraq, Normandy and The Channel.
- Ogma now reads the map from the mission. If it cannot, the frequency you call tells it the right map.
- All the friends in a group are placed on the same map.
- "No station" now says which airfield and which map Ogma is set to, with the ground and tower frequencies. The map is also written below the traffic window.

Good to know
- Restart DCS once so that Ogma reads the map. Without that, the frequency is enough.
- With friends, it is mostly the Ogma in control that must be up to date. Each of you should update.

## 0.34.1 — 27/12/2026

- Fixed: the voices no longer downloaded for a new user ("downloaded file does not match"). The publisher of the "Accurate" and French models replaced its files on 25 December. Their content was compared with the old one: it is identical, only the packaging changes.
- If a file is replaced again, Ogma finds the right version without being reinstalled, once the list is corrected on GitHub. Until then, it uses the "Light" model instead of having no voice.
- The error message now says whether the file was replaced, damaged on the way, or blocked by the network or an antivirus.

Good to know
- If your voices are already installed, there is nothing to download again.

## 0.34.0 — 27/12/2026

- Server indicator (new): under the DCS light, a line shows whether the server allows the export of your position and that of the other aircraft, and what this changes for Ogma.
- The light tells "position blocked" from "not in an aircraft yet".
- After an update, Ogma opens on a page that shows the new version and what is new. You can read it again in "Sharing and updates".
- The version number is shown in the window title and next to the Ogma name.

Good to know
- Restart DCS once so that Ogma knows whether you are in single player, on your own server or on someone else's. Without that, the indicator already works but says "This game".
- Tested with a fake DCS, not yet on a real server.

## 0.33.0 — 27/12/2026

Fixed, from your F-16C flight at Senaki
- An instruction read back correctly no longer gets an answer. "Contact Tower" is no longer repeated. A wrong transponder code is corrected once.
- "Report operations complete" read back is no longer taken for "operations complete". Same fix for all "report…" instructions.
- QNH, runway in use, wind, weather, transition level: understood by ground, tower, approach, en-route control, AWACS, Warrior and the range. "Runway news" or "Queen H", as written by speech recognition, are understood.
- "Give me Georgia Military frequency" gets the frequency, as for the other stations and airfields.
- "Contact Kutaisi Tower on 134.0" read back no longer makes Ogma change airfield.
- "Confirm overhead break?" stays pending if your answer is misheard.
- "Can I…" is no longer taken for CAM India, and "VFR entrance" is understood as an arrival.
- 28 airfields had another country's control (Bandar Abbas, Ramat David, Bardufoss, Mount Pleasant...).

Takeoff
- Tower first says "line up and wait", then clears you once the aircraft is lined up. "Request immediate departure" gives the clearance straight away.
- The transponder code is given during taxi.

Pressure and transition (new)
- The pressure is given in the aircraft's unit, then in the other one. A setting lets you keep only one.
- Transition altitude and level, published or calculated from the airfield, the terrain and the pressure. Announced by the ATIS, on arrival and in the descent.
- Altitudes in feet below, flight levels above, no level-off between the two. The crew reminds you of the altimeter setting as you pass; this can be turned off.

Good to know
- No need to restart DCS.
- To look for this kind of fault, an autopilot read back every ATC message in all the tests, including one departure and one arrival at 346 airfields. This version has not flown in DCS yet.

## 0.32.0 — 27/12/2026

"Friends only" mode (new)
- To fly together on someone else's server. Only those who have Ogma and the same code talk to ATC and hear it. A single control for the group, with a relay.
- No Ogma voice goes through SRS. Positions and messages go through the SRS server, encrypted. The others see one "Ogma, sans voix" line per friend.
- Another SRS server can be used as a relay.

AI aircraft
- ATC also commands them in Shared mode, if the game runs on the PC of a player who has Ogma and the option ticked. Their Ogma then takes control, unless a person is playing the controller.
- Never on someone else's server, nor in Friends only mode.

Good to know
- Every Ogma in a group must have this version.
- Tested with three Ogmas on a real SRS server, not in DCS.

## 0.31.0 — 27/12/2026

- Window: the options on the right are sorted into ten submenus, each showing its state. The header is lighter.
- Shared (SRS): Ogma joins the server your SRS is connected to by itself. If SRS is not connected, it waits.
- If SRS changes server, Ogma tells you and only follows if you click Shared again.
- The AWACS takes its callsign from the mission (Overlord, Magic, Wizard...). You can also type it yourself. It is used everywhere: voice, prompted phrases, guide.
- The "Simulator" source is now called "Phraseology training", in the window, the guide and the debriefing.

Good to know
- DCS must be restarted once after installing.
- None of this has been tried in DCS or with the real SRS client.

## 0.30.0 — 27/12/2026

Presets with military controllers (new)
- A military controller says "push channel 5" instead of the frequency, using your aircraft's presets read from the mission. Civil controllers always give the frequency.
- "Wrong preset, say frequency": it gives the frequency and does not give that channel again.
- Ogma's military stations listen on a free channel of your aircraft, in addition to their frequency.
- The presets and the stations listening on them are shown below the radios.
- "Military controllers" setting, ticked at first.

Good to know
- DCS must be restarted once after installing.
- Ogma does not see a preset changed in the cockpit.
- MiG-21bis: frequencies only.
- Reading tested on real missions, but nothing in DCS.

## 0.29.0 — 26/12/2026

Flight plan (new)
- "Flight plan" page: full form, distance and duration calculated, filing with control.
- A form to send to your friends: it opens in a browser, without Ogma. They send back a file or a code to paste.
- In Shared mode, filed plans pass from one Ogma to another by themselves, through the SRS server.
- ATC acknowledges the plan, uses its destination, altitude and number of aircraft, opens it at takeoff and closes it on arrival. On the radio: "confirm flight plan", "close flight plan".
- Plans are visible on the controller screen.

Good to know
- The old "destination and level" setting is now part of this page.
- Direct sending needs 0.29.0 on both sides.
- None of this has been tried in DCS.

## 0.28.0 — 26/12/2026

Controller screen (new)
- A person takes one or more positions, Ogma keeps the others.
- Radar, aircraft strips, suggested answers to say yourself on SRS or with Ogma's voice, ready-made instructions and free message.
- Adjustable delay, after which Ogma answers for you. Can be used from a tablet on the same network.

Sharing settings (new)
- A single file for the squadron: airfield, realism, zones, codes, strike, checklists, procedures, SRS address.
- Preview before applying, copy of the old settings. Nothing personal in the file.

Fixed
- A misheard airfield name that sounded like another airfield blocked the answer. The displayed frequency now decides.

Good to know
- To control with several people, everyone must have 0.28.0.
- None of this has been tried in DCS.

## 0.27.0 — 26/12/2026

Full debriefing (new)
- Strong points and points to work on in your radio work, with examples from the flight, and eight skills compared with your previous flights.
- Reaction time to each instruction, median by phase of flight, instructions left unanswered, hesitations.
- Estimated workload by phase, from the ground to final. It is an estimate: the calculation is written on the page.
- Progress charts from one flight to the next.

After the flight
- Instructor: a spoken review once you are stopped at parking. It can be turned off in the settings.
- Replay on the map: track, altitude, nearby aircraft and radio at the same moment.

Good to know
- Reaction time is measured by voice, not on the keyboard. Old flights do not have it.
- None of this has been tried in DCS.

## 0.26.0 — 26/12/2026

AWACS
- Guided intercept: "commit", cut-off headings, target manoeuvres, "judy", "skip it", next group.
- Surface-to-air threats: warning before you enter a site's range, heading to avoid it, safe route to an airfield or the target. Sites and route on the map.
- Group strike: time on target, roles, altitude blocks, departure order and correction when early or late. Common to everyone in Shared mode.

Good to know
- The export now sees surface-to-air defences out to 150 miles instead of 60. The mission must be restarted once.
- None of this has been tried in DCS.

## 0.25.0 — 26/12/2026

Military authentication (new, off by default)
- "Military codes" page: table, RAMROD word or password, to fill in or draw at random, and a kneeboard page.
- The AWACS, the JTAC and military control challenge you. You can challenge them too.

Closed runway (new)
- A bomb, a wreck or a vehicle closes the runway. A button closes it for practice.
- ATC offers holding, a diversion or another runway, then calls you back when it reopens. The ATIS says so.

Realism (each setting can be turned off)
- Radio range: distance and terrain weaken or cut the link.
- Controller mistakes: rare, never in an emergency, quickly corrected.
- Handover: the voice changes during the flight, without making you repeat anything.

Good to know
- None of this has been tried in DCS.

## 0.24.0 — 26/12/2026

AI aircraft (new, off by default)
- ATC holds the AI aircraft that are in your way, then releases them. In single player or in your own game.
- Two-aircraft escort, commanded by voice: cover, attack, hold fire, wait, go home.
- DCS may ask for permission: the lines to copy are in the guide. Ogma does not add them itself.

Missile trainer (new, off by default)
- Calls each missile coming at you, then says whether you would have been hit or how far away it passed.
- With AI aircraft ticked, the missile is destroyed just before impact.

Your voice
- "Test my voice" can now tune speech recognition to the phrases you read. The tuning is only kept if it does better.

Good to know
- The orders to AI aircraft and the trainer have been tested in a fake mission, never in DCS.
- The DCS script changes: restart DCS once after installing.

## 0.23.0 — 26/12/2026

Airfields
- 402 airfields: Bagram, Kabul and 54 airfields from 1944 with several runways added. Approximate position, to within a few hundred metres.
- 841 reporting points outside the Caucasus, based on real towns. 86 isolated airfields have none.
- Terrain relief of The Channel extended to the French coast.

Local procedures (new)
- Nellis: FLEX, FYTTR, DREAM and CRAIG departures, STRYK and ACTON recoveries, runway 21 preferred, break at 3500 feet.
- procedures.txt file to add your own, airfield by airfield.

French
- AWACS, JTAC, carrier and range speak and understand French. NATO code words stay in English.

Fixes
- "Accept tasking" gave the mission again instead of accepting it.
- "Cancel recovery" at the carrier restarted the recovery instead of cancelling it.

Good to know
- Nothing in this version has flown in DCS yet.

## 0.22.0 — 26/12/2026

Linking several Ogmas (new)
- In Shared mode, the Ogmas on the same SRS server find each other by themselves. A single control, positions are pooled, and another takes over if it drops out.
- Tested with three Ogmas on a real SRS server, not yet with real players. Everyone must have at least 0.22.0.

On board (new)
- Copilot: talks to ATC for you, reads back, or both.
- Crew chief: start-up, chocks, arming, marshalling to your parking spot. By voice only.
- Checklists read aloud for your aircraft, editable.

Range (new)
- Distance and position of each impact, best and average of a salvo, ranking kept in the debriefing.

Procedures (new)
- Hung ordnance, airfield arresting cables, departure and arrival without a radio using light signals, birds and pilot reports repeated in the ATIS.

Missions over the radio (new)
- Rescue, ferry flight, passenger, reconnaissance, to request from the AWACS. Can be turned off in the window.

Window
- "DCS subtitles" button at the top.
- Ogma on a phone or tablet on the same network, with an access code. Off by default.

Fix
- A new transponder code no longer reuses a code recently given to the same pilot.

Good to know
- The DCS script changes: it updates by itself.
- Nothing in this version has flown in DCS yet. The range score is the least certain part.

## 0.21.0 — 25/12/2026

Transponder
- New code at each change of agency: airfield, civil control, military control, neighbouring country. Ground, tower and approach of the same airfield share the same one.
- Modes depend on the aircraft. Military controllers ask for modes 1, 2 and 4 from aircraft that have them. No code is requested from aircraft without a Western transponder.
- "Negative mode 4", "only mode 3", "transponder inoperative" are understood.
- The list of modes has not been checked in DCS for every aircraft.

Phraseology
- After landing: "when vacated contact Ground". Before, tower handed you over while you were still on the runway.
- Nevada: American phraseology ("wind 270 at 10", "radar contact", "climb and maintain", "point").
- "Request QFE" gives the pressure at airfield level. The unit is spoken below 1000 hectopascals.
- "Landing" and "departing" are no longer confused for an aircraft moving fast on the runway.
- New requests: altitude of a point, engine shutdown.

Faults found by intensive testing, fixed
- ATIS crash at airfields in the southern hemisphere (Falklands).
- "Go around" repeated every second when the runway stayed occupied.
- Shared mode: two players close together on final could be cleared to land at the same time, or taken for a formation.
- Takeoff cleared in front of an aircraft that was landing, over the runway.
- Answers in French: remaining English words translated.
- Simulator tests: 346 airfields for departure and arrival, about 5,000 landings with several players, 20,000 garbled messages. None of this has flown in DCS yet.

## 0.20.0 — 25/12/2026

Weather (new)
- Runway in use facing the wind from 3 knots. Before, Ogma kept the usual runway up to 10 knots of tailwind.
- Batumi, Gelendzhik, Nalchik, Novorossiysk and Sochi: landing and departure directions imposed by the terrain, kept up to 6 knots of tailwind.
- Ogma reads the mission weather: surface wind, visibility, fog, dust, clouds, rain, temperature.
- The ATIS announces them, with the approach to expect: visual, ILS or radar. Also on request: "request airfield information".
- Bad weather: visual pilots are warned, special VFR or IFR advised. Carrier: Case I, II or III depending on ceiling and visibility.
- Airfields with several runways: runway change from 10 knots of crosswind, instead of 15.
- The DCS script changes: close and restart DCS once.
- Not tried in DCS yet. Dynamic weather: clouds and visibility unknown.

Fixes, from a real flight
- On the ground, a request for traffic patterns ("runway training", "re-enter the pattern") is understood, even after the takeoff clearance.
- "Unrestricted climb" is approved, instead of sending you downwind.
- "Take a goff" is understood as "taking off". No answer to a "bye-bye" after you have left the frequency.
- The log no longer records the Tacview failure every 3 seconds.

## 0.19.0 — 25/12/2026

One-click update (new)
- Ogma looks for a new version every day on its GitHub page. One click installs it and restarts Ogma. The file is checked first.
- The search can be turned off in the settings.

## 0.18.0 — 25/12/2026

French as an option (new)
- "ATC language" setting. Ground, tower, approach, en-route and ATIS speak French, and understand French and English.
- AWACS, JTAC, carrier, range and guard stay in English.
- To download once: speech recognition for 25 languages (488 MB) and French voice (80 MB). Nothing to download if you stay in English.
- School mode and advice in French. New "Speaking French" chapter in the guide.
- Tested with a synthetic voice and noise: about 8 phrases out of 10 understood. Not tried with a real voice yet.

## 0.17.0 — 25/12/2026

Learning (new)
- Nine graded exercises, from visual departure to carrier landing. Steps ticked live, score kept in the debriefing.

Interface (new)
- Map: route given by ATC, other airfields, "Centre on my aircraft" option.
- Kneeboard page written in Saved Games, loaded with the mission. DCS does not refresh it in flight.
- Subtitles in the centre of the picture, for VR. Not tried with a headset yet.

Controllers
- Varied personalities: speaking rate, greeting, strictness. Can be turned off in the settings.

Fixes
- Simulator: after a change of airfield, the aircraft could be placed too far away.

## 0.16.0 — 25/12/2026

Airfields (new)
- 79 more airfields, including Nellis, Creech, Dubai and Ramat David: 346 in total. 47 have several runways. The runway is chosen by the wind or at your request, "runway 21 left" included.
- ATC points out a line-up on the wrong runway and takes intersecting runways into account.
- ILS outside the Caucasus, where DCS has one. "request TACAN channel" gives the airfield's beacons.
- Real position of parking spots outside the Caucasus.

Also
- Flight plan: destination and level chosen in the window, used in the IFR clearance.
- Departure number and hold when other aircraft are taxiing.
- Carrier: a grade for each landing.

Not possible
- Published departures and arrivals (SID, STAR): DCS does not contain them.

## 0.15.0 — 25/12/2026

Operations (new)
- Warrior, forward air controller: 9-line, "cleared hot" or "abort", count of the remaining vehicles. Only if the server lets you see vehicles.
- Range: draw it on the map, Range Control clears each pass.
- Magic: ground alert and scramble, return corridor, transponder check, mission review.
- Ejected crew: position marked, heading and coordinates for the search, shared between players.
- Helicopters: departure from where you are and direct landing at parking.
- Simulator: "Ground targets" button.

Not possible
- Voice-controlled ground crew: DCS has no documented command for this without changing its installation.

## 0.14.0 — 25/12/2026

Formation and refuelling (new)
- One contact for the whole flight. Wingmen are no longer called as traffic. "request flight split" separates the aircraft on arrival.
- "vector to tanker" guides you to the join-up: heading, distance, closure speed.

Restricted zones (new)
- Right-click the map to draw a zone. ATC warns you before you enter, gives a heading to leave, then switches to the emergency frequency.

Emergencies (new)
- Emergency frequencies 121.5 and 243.0, monitored everywhere.
- "request divert" gives the nearest suitable airfield.
- Gear, hydraulic and other failures. Codes 7700, 7600 and 7500 recognised through SRS.
- Alert if the gear seems to be up on final. To be checked in DCS.

## 0.13.0 — 25/12/2026

On the ground (new)
- Detailed taxi routes at the 21 Caucasus airfields: "taxi to holding point Alpha, runway 13, via Whiskey". The route starts from your spot, and also goes to parking on the way back.
- "request progressive taxi" gives the next turn. Ogma warns you if you leave the route.

Radio chatter (new)
- In Solo, ATC talks to the other aircraft according to what they are doing. Can be turned off in the settings.
- One voice per controller.

Terrain relief (new)
- High points of 12 theatres. Radar vectors now exist outside the Caucasus, where the terrain allows it.
- Vectoring altitudes 1000 feet above the terrain, descents that are too low refused, "low altitude" alert.
- "request minimum safe altitude".

Also
- Wake turbulence announced behind a heavy aircraft.
- "minimum fuel" and "bingo fuel" have their own answer. "emergency fuel" is an emergency.

Fixes
- Radar vectors to a runway oriented between 000 and 090: the same heading was repeated endlessly when the aircraft came from the right.

## 0.12.0 — 25/12/2026

Shared mode (new)
- Ogma connects to your SRS server and controls every player. They talk to it and hear it with their SRS, without installing anything. Only one person runs Ogma.
- Each player is followed individually. ATC separates them from each other and does not give a runway already promised to someone else.
- Solo or Shared is chosen in the window, with the list of players and the frequencies they listen to.
- Only what is said on ATC frequencies is transcribed.
- ATIS, AWACS and carrier also work in Shared mode. The other players can type "atc …" in the game chat.

## 0.11.0 — 25/12/2026

In DCS (new)
- Subtitles: ATC messages and what Ogma understood are shown in the game. Position, size and on/off in the settings.
- Game chat: "atc request taxi" talks to Ogma. The answer is shown to you only.
- The link adds two files in Saved Games (Scripts\Hooks\OgmaHook.lua and Scripts\Ogma\OgmaSubtitles.dlg). Close and restart DCS once. "Uninstall the link" removes them.

Learning (new)
- School mode: Ogma prompts the next phrase to say, in its window and in the game.
- Each message is scored out of 10, with the matching advice.
- Debriefing: transcript, frequent mistakes, landings and comparison with your previous flights.

ATIS (new)
- Each airfield has its ATIS frequency (tower + 0.6 MHz), read in a loop when a radio is tuned to it. "information Bravo" on first call is checked.

Fixes
- Reading back the pressure or the wind with an instruction is no longer taken for a request.
- Simulator: an aircraft cleared for takeoff while taxiing no longer gets stuck.

## 0.10.0 — 25/12/2026

Guide (new)
- "Guide" button at the top of the window: what Ogma can do, six lessons, every phrase with its meaning in French. The triangle plays the phrase. Search by word.

AWACS (new)
- "Magic" has its own frequency. You talk to it on one radio, ATC stays on the other.
- "bogey dope", "picture", "declare", "vector to home plate", "vector to mother", "vector to tanker", "alpha check". After first contact, it calls a nearby threat by itself.
- It only sees the aircraft the server lets it see. Otherwise: "no picture available".

Carrier (new)
- Marshal, Carrier Tower and Carrier Approach, each on its own frequency. Case I, II and III, from holding to the ball, bolter and catapult launch included.
- Case I by day, Case III at night. DCS does not give the weather: to change, "request case two" or "request case three".
- The ship is read from DCS: heading, speed, position.

Test my voice (new)
- 26 phrases to read: Ogma shows what it hears and what it understands. The recordings stay on this PC and will be used to tune Ogma to your voice.

Simulator
- "Carrier" start and "Enemy fighters" traffic.

Understanding
- "request closed traffic" is no longer taken for a request for traffic information.

## 0.9.0 — 25/12/2026

Civil and military en-route control (new)
- Two more agencies per region, each with its own frequency, shown in Ogma. You move from one to the other by voice: "request military control, tactical", "request civil control, IFR to Kutaisi", "operations complete". The agency you leave closes your flight and gives the frequency; the next one already knows your request.
- Three regimes: VFR, IFR, and "tactical" with the military (separation is up to you). "CAM", "CAG", "OAT" and "GAT" are understood everywhere.
- On the ground: "request military VFR departure". Under IFR, automatic handover to the approach of the arrival airfield at about 35 miles.
- Change of region in flight: handover to the neighbouring agency.

By theatre
- Caucasus: Tbilisi Radar, Rostov Control. Nevada: Los Angeles Center, Nellis Control. Iraq: Baghdad Control, Kingpin. Germany: Rhein Radar. Kola: Polaris, Sweden, Helsinki, Murmansk Control. Syria, Sinai, Persian Gulf, Afghanistan, South Atlantic: each country's control.
- "Operational / general air traffic" (OAT, GAT) only in West Germany, Norway, Sweden, Israel and the Falklands. In Nevada, American vocabulary. Elsewhere, "civil" and "military".
- VFR code: 7000; 1200 in Nevada; 0060 to 0077 in Georgia; 0021 or 0022 in West Germany. Individual code for IFR and tactical.
- Normandy and The Channel: no en-route control and no transponder.

Transponder
- Light traffic: a code, no ident. From 3 aircraft within 40 miles, or just one within 5: "squawk … ident" on first contact. Heavy traffic (8 aircraft): ident at each change of agency, then from time to time (at least 5 minutes apart).
- SRS connected: Ogma reads the code and ident from the cockpit if SRS transmits them for your aircraft, and points out a wrong code or a missing ident. Otherwise, say "squawking ident".

Limits
- En-route frequencies are chosen by Ogma. Military names are neutral ("Georgia Military"), except Nellis Control and Kingpin. "Murmansk Control" and "East Germany Control" are also Ogma's choices.
- If the positions of the other aircraft are missing, traffic is considered light.

## 0.8.0 — 24/12/2026

IFR (new). ICAO phraseology (EASA and British CAP 413); radar vectors down to the threshold following military practice (FAA 7110.65).
- Clearance on the ground: "request IFR clearance to Kutaisi, flight level 160". Ground gives the runway, climb, altitude and transponder code, then checks that you read back the code.
- Departure: tower hands you over to approach, which identifies you, climbs you and gives you the route. At 15 miles, it hands you over to the approach of the arrival airfield.
- In flight: "request descent to 5000 feet", "request flight level 200", "request holding", "cancel IFR".
- ILS approach: "request ILS approach". Vectors, clearance, "report established", then tower. Caucasus ILS: Batumi 13, Kobuleti 07, Senaki 09, Kutaisi 07, Vaziani 13 and 31, Tbilisi 13R and 31L, Mineralnye Vody 12 and 30, Nalchik 24, Beslan 10, Sochi 06.
- Radar approach: "request radar approach" (or "PAR", "talkdown"). Ogma talks continuously: heading, centreline, glide path, distance, landing clearance. No answer needed. This is the default choice for aircraft without a civil ILS, such as the F/A-18C.
- Missed approach: "going around" or "going missed". Climb, heading, then a new approach.

VFR
- New requests: runway crossing, orbit, traffic information service, simulated engine failure ("request simulated flameout", "high key", "low key").

Limits
- Ogma does not know the terrain. It only gives radar vectors to runways where it is safe; elsewhere it says "own terrain separation".
- Outside the Caucasus, ILS frequencies are not known: the approach is flown on radar.

## 0.7.0 — 24/12/2026

Understanding
- Speech recognition setting fixed: the old one returned some messages spoken with a French accent as empty.
- Second reading by sound: when the text is not enough, each group of words is compared with the pronunciation of radio phrases, taking into account the French accent and the phase of flight.
- Fewer "say again": Ogma only asks for what is missing ("say your position", "confirm ready for departure", "say your request, start-up or taxi"). Answering "affirm" is enough.
- When in doubt, Ogma suggests what it understood ("confirm downwind") instead of acting.
- Pressing the radio key without speaking is no longer taken for a "yeah" or an "okay".

## 0.6.0 (24/12/2026)

**Handovers between positions**
- Tower no longer sends back to approach an aircraft that approach has just handed over. It takes charge of it: "continue visual approach runway 07, number 1, report 5 mile final".
- Same rule between ground and tower on departure.
- Going back to approach is still possible after a go-around, a cancellation, or if you ask for vectors again later.
- Your request follows you: if tower sends you to approach for vectors, a simple hello to approach is enough, it already knows your request.
- The "contact Tower" reminder waits one minute instead of a few seconds.

**Understanding, from the flight of 24 December**
- "Good day" on first contact is a hello, no longer a goodbye.
- "Abort" and "cancel last request" cancel the approach in progress.
- Heading and altitude read back on their own ("two six five, three thousand feet") are accepted.
- "In base", "Dunwin", "for touching", "over a break" and "agree" are understood.

## 0.5.0 (24/12/2026)

- Radio page, at the top of the window: aircraft type, then each radio with its frequency in large figures, live. It shows the radio that is transmitting, the one receiving, those that are off, and the ATC position on each frequency.
- The same page opens in a small window that stays on top of the others: "Open in a small window" button, or right-click the Ogma icon then "Aircraft radios". DCS must be windowed or in borderless full screen for you to see it on top.
- If the frequencies are not read, the page says why.

## 0.4.0 (24/12/2026)

- No more manual choice: the ground, tower, approach and "all" buttons are gone. The frequencies set in the aircraft decide.
- "Radio report" button: aircraft, each radio, DCS device number, frequency, on or off, SRS key, ATC position listening and time of the last reading, live. The report is copied in one click and says why a value is missing.
- If the aircraft does not give its radios (F-15C, Su-27...), Ogma uses those from SRS when SRS is connected to a server. Otherwise, every position hears you.
- From this version on, the DCS link updates by itself in flight. You must restart the mission one last time after installing 0.4.0.
- "Batumi Tower" and "request landing" are better recognised when the voice is badly transcribed ("but meter work", "batch meter war", "request any"...).
- The position is also recognised when the callsign is said first: "Colt 1-1, Batumi Tower, ...".

## 0.3.0 (24/12/2026)

- The SRS radio keys are picked up automatically. Ogma reads your SRS settings without changing them and chooses the profile named after the aircraft, otherwise "default".
- Each key transmits on its own radio: in the F/A-18, radio 1 = COMM 1 and radio 2 = COMM 2. The order of the radios is known for aircraft supported by SRS whose cockpit can be read.
- The window shows the aircraft, its radios, their frequency, their key and the position you can talk to. Nothing to choose.
- If nobody is listening on the frequency, or if the radio is off, the message is neither recorded nor transcribed, and Ogma says why.
- Simplified aircraft (F-15C, Su-27...): their radios cannot be read, the position is still chosen in the window.
- Limit: SRS keys assigned to a joystick hat are not read.

## 0.2.0 (24/12/2026)

**Airfields**
- 21 Caucasus airfields based on their charts: runways, holding points, patterns, altitudes, reporting points. 246 single-runway airfields from the other DCS maps, with runways and frequencies only. The airfields with several runways on those maps are still missing.
- Reporting points can be used on the radio both ways: "Kobuleti Tower, Colt 1-1, inbound via point South", "Colt 1-1, point South", "where is point South". ATC brings you in through the right point for the runway.
- Airfield chosen by itself (the nearest), by calling it on the radio, by its frequency, or by hand in Settings.
- The headings given by ATC were about 6 degrees off at Batumi: fixed.

**Radio**
- Ground, tower and approach each have their own frequency and only hear that one. On a wrong frequency, nobody answers; the window discreetly shows "Not received" and the reason.
- The frequency is read from the cockpit. If the aircraft does not allow it, the position is chosen in the window. The check can be turned off.
- Tower keeps the DCS frequency. Ground is at +0.2 MHz and approach at +0.4 MHz, because DCS does not provide any.
- The aircraft's callsign and the player's name are both accepted. ATC answers with the one you use.

**Understanding**
- Callsign recognised even when misheard ("Cult", "Call it", "twenty one" for "Colt one one").
- Airfield and point names recognised even when distorted. "Gear down" and "will report..." no longer trigger a needless answer.
- Landing clearance already given: short answer instead of the full message.
- Option to keep your last 60 microphone messages, on this PC only, in order to correct Ogma. Off at first.

**Other**
- "DCS paused" instead of "disconnected" when the mission is paused.
- The link script updates when Ogma starts. Restart the mission afterwards.

## 0.1.5 (24/12/2026)

- Automatic connection to DCS through Tacview when it is active in DCS with its real-time telemetry: nothing to install, no mission to restart. Wind and pressure still need the Ogma link.
- In multiplayer, Tacview delays its positions by 10 minutes by default. Ogma then ignores them, and you need the link.
- "Install the link" button shown at the top of the window as long as the link is missing.
- Fixed: a carrier could be taken for an aircraft in the Tacview data.

## 0.1.4 (24/12/2026)

- Fixed: the icon near the clock was transparent.

## 0.1.3 (24/12/2026)

- Joystick button to talk to ATC, in Settings, "Joystick button". It works alongside the keyboard key.
- All buttons are accepted, including beyond the 32nd. Switches that are already on no longer get in the way of the assignment.
- The button is still recognised if the joystick is moved to another USB port.

## 0.1.2 (24/12/2026)

- Closing the window no longer stops Ogma: it stays near the clock, with a message to remind you.
- Icon: click to reopen the window, right-click to see the state of DCS or quit for good.
- Updates possible without closing Ogma: an `Ogma-maj.exe` file placed next to `Ogma.exe` is offered in the icon's menu, or installed at the next launch.

## 0.1.1 (24/12/2026)

- Automatic connection: as soon as DCS sends its data, Ogma leaves the simulator and switches to DCS.
- Light at the top of the window: green (connected), orange (DCS running but not in a mission, or position unavailable), red (not connected), with the explanation.
- Message at each connection and disconnection. Ogma can be closed and restarted while DCS is running.
- Logo: a Celtic torc open like a mouth, from which comes a spear engraved with the name "OGMA" in ogham script.

## 0.1.0 (24/12/2026)

First version: Solo mode, VFR, Batumi (Caucasus), in English.

**ATC**
- Start-up, taxi, line-up, takeoff, traffic pattern, touch-and-go, low pass, go-around, landing, vacating the runway and return to parking.
- Arrivals inspired by Falcon BMS: overhead break, straight-in, downwind or base, radar vectors to a visual approach runway 13.
- Runway chosen from the wind: landing on 13 and takeoff on 31 in light wind, as at Batumi. Can be set by hand.
- Readback checked: a wrong runway is corrected.
- Free wording understood ("taking off", "rolling", "ready to go"). When in doubt, ATC asks you to repeat or confirm.

**Deconfliction**
- Takeoff held if an aircraft is on final or on the runway, then cleared by itself when the way is clear.
- Number in the pattern, extended downwind, go-around if the runway stays occupied.
- Traffic information and collision alert with a suggested manoeuvre.
- Without the position of the other aircraft, ATC guides you as if you were alone.

**Application**
- Local voices and speech recognition, without account or subscription. One-time download of 598 MB (220 MB with light recognition).
- Built-in simulator, to test without DCS.
- DCS link in Saved Games, with a backup of your `Export.lua` and an uninstaller. Nothing in the DCS installation folder.
- Real-time Tacview as an option.
- Misunderstood phrases saved on your PC, in `%LOCALAPPDATA%\Ogma\phrases-incomprises.jsonl`.

**Not available yet**
- Shared mode through SRS, game chat, IFR, other airfields, French.

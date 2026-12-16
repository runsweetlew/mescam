package main

import (
	"fmt"
	"strings"
)

// Built-in inspection templates for MARS Energy Solutions EPC work on PV and
// BESS projects. The three site walk templates are generated from the MARS
// Site Walk Photo Guide (10 scenes, 96 shots); the rest cover the build.

// ─── Site Walk Photo Guide data ─────────────────────────────────

type swScope int

const (
	scopeAll swScope = iota
	scopePV
	scopeBESS
)

type swShot struct {
	Code      string
	Label     string
	Desc      string
	Frames    string // any of W, M, C
	Scope     swScope
	IfPresent bool
}

type swScene struct {
	Num    string
	Name   string
	ForPV  bool
	ForESS bool
	Shots  []swShot
}

func S(code, label, desc, frames string, scope swScope, ifPresent bool) swShot {
	return swShot{code, label, desc, frames, scope, ifPresent}
}

const (
	all  = scopeAll
	pv   = scopePV
	bess = scopeBESS
	opt  = true
	req  = false
)

var siteWalkScenes = []swScene{
	{"01", "Arrival and site context", true, true, []swShot{
		S("01.01", "Address or site sign", "Street number or sign legible. Proves which site this folder belongs to.", "W", all, req),
		S("01.02", "Approach from the street", "The entrance as a truck sees it. Curb cuts, gates, turns.", "W", all, req),
		S("01.03", "Property corners, looking in", "Stand at each corner and shoot across the site. Four photos minimum.", "W", all, req),
		S("01.04", "Every building elevation", "North, south, east and west faces. Note the direction in the caption.", "W", all, req),
		S("01.05", "Map pin screenshot", "Satellite view with a pin on the proposed equipment area.", "W", all, req),
		S("01.06", "Gates and access width", "Tape measure across the opening, in frame.", "WM", all, req),
		S("01.07", "Overhead clearance on the route", "Canopies, wires, tree limbs and height bars between the street and the work area.", "WM", all, req),
		S("01.08", "Truck and crane staging", "Where a flatbed can park and a crane can set outriggers.", "W", all, req),
		S("01.09", "Neighbors and adjacent use", "Homes, schools, windows facing the site. Drives setbacks, noise and screening.", "W", all, req),
		S("01.10", "360 panorama from the work area", "One slow panorama from where the equipment will go.", "W", all, req),
	}},
	{"02", "Utility service and metering", true, true, []swShot{
		S("02.01", "Meter in context", "The wall or pad it lives on, with doors, gear and anything nearby.", "W", all, req),
		S("02.02", "Meter and socket", "Whole meter, socket and seals, straight on.", "M", all, req),
		S("02.03", "Meter nameplate", "Meter number, form, class, voltage, Kh. Every character readable.", "C", all, req),
		S("02.04", "Meter display, every screen", "Let it cycle: kWh, peak kW, TOU registers. A 30-second video works.", "C", all, req),
		S("02.05", "Communication module", "AMI radio or modem label, if separate from the meter.", "C", all, opt),
		S("02.06", "CT cabinet and ratio label", "Current transformer enclosure and the CT ratio sticker.", "MC", all, opt),
		S("02.07", "Every additional meter", "House, tenant, irrigation, EV. Shoot each one and its nameplate.", "WC", all, opt),
		S("02.08", "Service entrance", "Overhead drop and weatherhead, or underground riser.", "WM", all, req),
		S("02.09", "Utility pole and pole tag", "Pole in context, then the tag number up close.", "WC", all, opt),
		S("02.10", "Service transformer", "Pad or pole mount, with the clearances around it.", "WM", all, req),
		S("02.11", "Transformer nameplate and utility ID", "kVA, voltages, impedance, utility asset number. Stay outside the fence.", "C", all, req),
		S("02.12", "Primary switch or utility cabinet", "Any utility-owned gear on site. Photograph, never open.", "WC", all, opt),
		S("02.13", "Recent utility bill", "With the customer's permission. Account and meter numbers visible.", "C", all, req),
	}},
	{"03", "Main switchgear", true, true, []swShot{
		S("03.01", "Electrical room from the door", "Layout, working clearance and any room for new equipment.", "W", all, req),
		S("03.02", "Full gear lineup", "Every section, straight on. Step back or shoot a panorama.", "W", all, req),
		S("03.03", "Switchgear nameplate", "Manufacturer, amps, voltage, phase and wire, SCCR or AIC, date.", "C", all, req),
		S("03.04", "Main breaker", "Frame size, trip rating and trip-unit settings if visible.", "MC", all, req),
		S("03.05", "Each section and its breakers", "Breaker ratings and labels readable.", "M", all, req),
		S("03.06", "Spaces and spare breakers", "Open positions where a new breaker could land.", "C", all, req),
		S("03.07", "Panel schedule or directory", "Flat, square, no glare.", "C", all, req),
		S("03.08", "Posted single-line diagram", "Often framed on the wall. Get all of it, then the title block.", "C", all, opt),
		S("03.09", "Arc flash label", "Incident energy, boundary and study date.", "C", all, opt),
		S("03.10", "Grounding and bonding", "Grounding electrode conductor and ground bar, where visible.", "M", all, req),
		S("03.11", "Wall and floor space beside the gear", "Tape measure in frame. Height, width and depth.", "W", all, req),
		S("03.12", "Conduit entries", "Top or bottom entry, and the path out of the room.", "M", all, req),
		S("03.13", "Condition flags", "Rust, water staining, scorch marks, hot smell, buzzing. Shoot it and note it.", "C", all, opt),
	}},
	{"04", "Disconnects, subpanels and existing systems", true, true, []swShot{
		S("04.01", "Existing disconnects", "Amps, voltage, fused or not, fuse size.", "WC", all, req),
		S("04.02", "Subpanels", "Label, rating and directory for each.", "WC", all, req),
		S("04.03", "Generator", "Nameplate kW, voltage, fuel type and tank.", "WC", bess, opt),
		S("04.04", "Automatic transfer switch", "Nameplate amps and which loads it carries.", "WC", bess, opt),
		S("04.05", "Existing solar", "Inverters, combiners, disconnects, placards and the point of connection.", "WC", all, opt),
		S("04.06", "Existing storage or UPS", "Nameplates and the loads they protect.", "WC", all, opt),
		S("04.07", "EV chargers", "Count, kW rating and the panel that feeds them.", "WC", all, opt),
	}},
	{"05", "Big loads", false, true, []swShot{
		S("05.01", "Rooftop HVAC units", "Count them. Nameplates on two or three.", "WC", bess, opt),
		S("05.02", "Chillers, compressors, boilers", "Nameplates: kW or HP, voltage.", "WC", bess, opt),
		S("05.03", "Process equipment and large motors", "Anything that starts big and runs hard.", "WC", bess, opt),
		S("05.04", "Refrigeration and freezers", "Walk-ins, racks, condensers.", "WC", bess, opt),
		S("05.05", "Building controls panel", "BMS or energy management system, make and model.", "MC", all, opt),
	}},
	{"06", "Proposed storage location", false, true, []swShot{
		S("06.01", "The spot, four directions out", "Stand where the pad would go and shoot north, south, east and west.", "W", bess, req),
		S("06.02", "The spot, four sides in", "Walk out 30 feet and shoot back at it from each side.", "W", bess, req),
		S("06.03", "Ground surface", "Asphalt, concrete, gravel or soil. Cracks and settlement.", "MC", bess, req),
		S("06.04", "Slope", "Phone level app sitting on the ground, in frame.", "C", bess, req),
		S("06.05", "Distance to buildings", "Tape to walls, doors, windows and air intakes.", "W", bess, req),
		S("06.06", "Distance to the property line", "Fence or marker in frame, tape if close.", "W", bess, req),
		S("06.07", "Look up", "Overhead lines, tree canopy, roof overhangs.", "W", bess, req),
		S("06.08", "Drainage and flooding", "Low spots, water stains, storm drains.", "WM", bess, req),
		S("06.09", "Fire hydrant and fire lane", "Hydrant in the same frame as the spot if you can.", "W", bess, req),
		S("06.10", "Fire department connection and Knox box", "Location on the building.", "C", bess, opt),
		S("06.11", "Fire alarm panel", "The new system will tie in. Make and model.", "WC", bess, req),
		S("06.12", "Vehicle exposure", "Parking stalls and drive aisles nearby. Bollards likely.", "W", bess, req),
		S("06.13", "Buried utility clues", "Paint marks, valve boxes, manholes, cleanouts, irrigation heads.", "WM", bess, opt),
		S("06.14", "Nearest noise receptor", "Closest window or home, shot from the spot.", "W", bess, req),
		S("06.15", "Indoor option", "Room size, door width, ventilation, sprinklers.", "WC", bess, opt),
	}},
	{"07", "Solar on the roof", true, false, []swShot{
		S("07.01", "Roof access", "Ladder, hatch or stairs. How you got up is how the crew gets up.", "W", pv, req),
		S("07.02", "Roof from every corner", "Panorama from all four corners.", "W", pv, req),
		S("07.03", "Membrane close-up", "TPO, EPDM, built-up, metal or shingle. Seams included.", "C", pv, req),
		S("07.04", "Roof condition", "Ponding, blisters, cracks, patches, soft spots.", "MC", pv, req),
		S("07.05", "Roof warranty plate", "Manufacturer tag near the hatch or on the parapet.", "C", pv, opt),
		S("07.06", "Rooftop equipment and obstructions", "HVAC, vents, skylights, drains, gas lines.", "W", pv, req),
		S("07.07", "Parapets and edges", "Height with a tape in frame.", "M", pv, req),
		S("07.08", "Shading to the south", "Trees, taller buildings, rooftop units.", "W", pv, req),
		S("07.09", "Structure from below", "Interior ceiling: deck type, joists or trusses.", "WM", pv, req),
		S("07.10", "Existing roof conduit and penetrations", "Runs and curbs already up there.", "M", pv, opt),
		S("07.11", "Fall protection and anchors", "Existing anchors, guardrails, hatch rails.", "MC", pv, opt),
	}},
	{"08", "Solar on the ground or over parking", true, false, []swShot{
		S("08.01", "Array area from every corner", "Wide, four corners.", "W", pv, req),
		S("08.02", "Terrain", "Slope, rock, vegetation, standing water.", "WM", pv, req),
		S("08.03", "Access route, mapped", "Satellite screenshot with the likely route traced from the nearest public road to the array.", "W", pv, req),
		S("08.04", "Access route, on the ground", "Walk or drive it. Shoot the entry point, gates, culverts, ditches, soft ground and tight turns.", "WM", pv, req),
		S("08.05", "Existing roads and lanes", "Gravel roads, farm lanes or drives that could carry trucks. Surface, condition and width with a tape.", "WM", pv, opt),
		S("08.06", "Shading to the south", "Trees, buildings, berms.", "W", pv, req),
		S("08.07", "Parking layout", "Rows, islands, drive aisles, accessible stalls.", "W", pv, req),
		S("08.08", "Light poles and bases", "Count them. Note which might move.", "M", pv, req),
		S("08.09", "Drain inlets and curbs", "Inside the canopy footprint.", "M", pv, req),
		S("08.10", "Vehicle height needs", "Fire lanes, delivery docks, height bars.", "W", pv, req),
	}},
	{"09", "The path between", true, true, []swShot{
		S("09.01", "Segment by segment", "Every straight run and every turn, start to finish, in order.", "W", all, req),
		S("09.02", "Wall and floor penetrations", "Material and thickness where conduit would pass.", "M", all, req),
		S("09.03", "Trench surfaces", "Asphalt, concrete, landscaping, sidewalk crossings.", "WM", all, req),
		S("09.04", "Interior runs", "Ceiling height, cable tray and obstructions.", "W", all, opt),
		S("09.05", "Fire-rated walls", "Rating labels above ceilings or on doors.", "C", all, opt),
		S("09.06", "Roof-to-ground drop", "Where solar conduit would come down the building.", "W", pv, req),
	}},
	{"10", "Communications and paperwork", true, true, []swShot{
		S("10.01", "Cell signal at the equipment spot", "Screenshot of signal bars, taken at the spot.", "C", all, req),
		S("10.02", "IT or network closet", "Space and power for monitoring hardware.", "W", all, opt),
		S("10.03", "Internet handoff", "Router or demarc location.", "M", all, opt),
		S("10.04", "Site plan or as-builts", "Photograph every sheet flat, title block included.", "C", all, opt),
		S("10.05", "Electrical drawings", "Single-line and panel schedules from the facility binder.", "C", all, opt),
		S("10.06", "Permits and inspection tags", "Posted permits, recent electrical work.", "C", all, opt),
	}},
}

func framesText(f string) string {
	var parts []string
	for _, r := range f {
		switch r {
		case 'W':
			parts = append(parts, "Wide")
		case 'M':
			parts = append(parts, "Medium")
		case 'C':
			parts = append(parts, "Close")
		}
	}
	return strings.Join(parts, " + ")
}

func scopeText(s swScope) string {
	switch s {
	case scopePV:
		return "PV"
	case scopeBESS:
		return "BESS"
	}
	return "All projects"
}

// siteWalkTemplate builds a site walk template for the given scope.
func siteWalkTemplate(name, desc string, wantPV, wantBESS bool) seedTemplateData {
	t := seedTemplateData{Name: name, Description: desc}
	for _, sc := range siteWalkScenes {
		if !((wantPV && sc.ForPV) || (wantBESS && sc.ForESS)) {
			continue
		}
		cat := seedCategoryData{Name: sc.Num + " " + sc.Name}
		for _, sh := range sc.Shots {
			if sh.Scope == scopePV && !wantPV || sh.Scope == scopeBESS && !wantBESS {
				continue
			}
			d := framesText(sh.Frames) + " · " + scopeText(sh.Scope)
			if sh.IfPresent {
				d += " · If present (mark N/A if not on site)"
			}
			d += ". " + sh.Desc
			cat.Items = append(cat.Items, seedItemData{
				Label:        fmt.Sprintf("%s %s", sh.Code, sh.Label),
				Description:  d,
				RequirePhoto: true,
			})
		}
		if len(cat.Items) > 0 {
			t.Categories = append(t.Categories, cat)
		}
	}
	t.Categories = append(t.Categories,
		seedCategoryData{Name: "Ask while you walk", Items: []seedItemData{
			{Label: "Roof", Description: "How old is it? Any warranty? Planned replacement? Record the answer in notes."},
			{Label: "Ownership", Description: "Own or lease? If leased, who approves roof and site work?"},
			{Label: "Loads", Description: "New equipment, EV fleet or electrification coming?"},
			{Label: "Outages", Description: "How often does power go out? What has to stay on?"},
			{Label: "Rate", Description: "Which utility rate are you on? Demand charges?"},
			{Label: "History", Description: "Any recent electrical upgrades or studies?"},
			{Label: "Access", Description: "Who holds keys to the electrical room and roof?"},
			{Label: "Hours", Description: "When does the site run? When is it safe to shut down?"},
		}},
		seedCategoryData{Name: "Before you leave the lot", Items: []seedItemData{
			{Label: "Every nameplate readable at full zoom", Description: "Zoom into each one on the phone. If you can't read it, engineering can't either."},
			{Label: "Meter display: every screen captured"},
			{Label: "Equipment spot shot from four sides, in and out"},
			{Label: "Full path from new equipment to the gear, in order"},
			{Label: "Roof from all four corners (solar)"},
			{Label: "A tape measure in every distance shot"},
			{Label: "Narrated walk-through video", Description: "Thirty seconds walking the electrical room and the equipment spot, talking through what you see.", RequirePhoto: true},
			{Label: "Facility contact: name, title, cell, best time", Description: "Record in notes."},
			{Label: "Open questions written down", Description: "Record in notes before you drive off."},
		}},
	)
	return t
}

// ─── EPC build templates ────────────────────────────────────────

func it(label, desc string, photo bool) seedItemData {
	return seedItemData{Label: label, Description: desc, RequirePhoto: photo}
}

func defaultInspectionTemplates() []seedTemplateData {
	return []seedTemplateData{
		siteWalkTemplate(
			"Site Walk Photos · PV + BESS",
			"MARS Site Walk Photo Guide, all 10 scenes. Wide, medium, close on every piece of equipment. Use for solar plus storage opportunities.",
			true, true),
		siteWalkTemplate(
			"Site Walk Photos · PV only",
			"MARS Site Walk Photo Guide, solar scenes (01 to 04, 07 to 10). Use for PV-only opportunities.",
			true, false),
		siteWalkTemplate(
			"Site Walk Photos · BESS only",
			"MARS Site Walk Photo Guide, storage scenes (01 to 06, 09, 10). Use for storage-only opportunities.",
			false, true),

		{
			Name:        "Pre-Construction & Mobilization",
			Description: "Confirm the site, paperwork and logistics are ready before the crew mobilizes.",
			Categories: []seedCategoryData{
				{Name: "Paperwork on site", Items: []seedItemData{
					it("Building / electrical permit posted", "Permit card visible, scope matches the IFC set.", true),
					it("Issued-for-construction drawing set", "Current revision on site, superseded sets removed.", false),
					it("Utility interconnection approval", "Approval to construct on file. Note any conditions.", false),
					it("Site-specific safety plan and JHA", "Reviewed and signed by the crew.", false),
					it("811 / utility locate ticket", "Ticket number and expiry recorded in notes.", true),
				}},
				{Name: "Existing conditions", Items: []seedItemData{
					it("Pre-existing damage documented", "Roof, pavement, landscaping, building finishes. Protects against claims.", true),
					it("Roof condition before work (PV rooftop)", "Membrane, flashing, drains. Note ponding or damage.", true),
					it("Equipment pad area (BESS)", "Grade, surface, drainage at the proposed pad.", true),
					it("Main switchgear before tie-in", "Nameplate and spare positions as found.", true),
				}},
				{Name: "Logistics", Items: []seedItemData{
					it("Laydown and staging area", "Fenced or marked, clear of fire lanes.", true),
					it("Crane / lift plan and pad locations", "Outrigger spots, overhead lines, ground bearing.", true),
					it("Delivery route and access width", "Gates, turns, height limits checked against truck size.", true),
					it("Site security and fencing", "Temporary fence, signage, lockable storage.", true),
					it("Sanitation, power and water", "Toilets, temp power and water available.", false),
				}},
				{Name: "Coordination", Items: []seedItemData{
					it("Kickoff with facility contact", "Hours, access, shutdown windows and keys agreed.", false),
					it("Shutdown / outage window scheduled", "Date, duration and customer sign-off recorded in notes.", false),
					it("Long-lead equipment delivery dates confirmed", "Modules, inverters, BESS enclosures, switchgear, transformer.", false),
				}},
			},
		},

		{
			Name:        "PV Installation QA",
			Description: "Quality checks during and after solar installation: racking, modules, wiring, inverters, grounding and labeling.",
			Categories: []seedCategoryData{
				{Name: "Racking and attachments", Items: []seedItemData{
					it("Attachment layout matches drawings", "Spacing, edge and corner zones per structural letter.", true),
					it("Roof penetrations flashed and sealed", "Flashing installed per manufacturer, no exposed fasteners.", true),
					it("Ballast count and placement (ballasted)", "Matches ballast plan per row.", true),
					it("Ground mount piles / foundations", "Embedment, plumb and torque or concrete per spec.", true),
					it("Carport columns and footings", "Anchor bolts, grout, column plumb.", true),
					it("Racking torque marks", "Torque-striped fasteners, spot-check with wrench.", true),
					it("Thermal expansion gaps", "Rail splices and gaps per manufacturer.", false),
				}},
				{Name: "Modules", Items: []seedItemData{
					it("Module make, model and wattage match submittal", "Shoot one module label.", true),
					it("Clamps in manufacturer zones", "Clamp positions and torque.", true),
					it("No damaged modules", "Cracked glass, frame damage, backsheet scratches. Flag serials in notes.", true),
					it("Row alignment and tilt", "Straight rows, tilt per design.", true),
					it("Module serial numbers recorded", "Scan or photo per string for warranty.", false),
				}},
				{Name: "DC wiring", Items: []seedItemData{
					it("Wire management", "Cables clipped, no contact with roof or sharp edges, drip loops.", true),
					it("Connectors matched and fully seated", "Same manufacturer pairs, no cross-mating.", true),
					it("String labels at combiners / inverters", "String IDs match the string map.", true),
					it("Combiner boxes", "Fuse sizes, terminations, torque marks.", true),
					it("Conduit, fittings and expansion joints", "Supports, expansion fittings on long runs, sealed entries.", true),
					it("Rapid shutdown devices installed", "MLPE or RSD per design, initiator location.", true),
				}},
				{Name: "Inverters and AC", Items: []seedItemData{
					it("Inverter mounting and clearances", "Working space, ventilation, shade.", true),
					it("Inverter nameplates", "Model, serial, rating. Close-up readable.", true),
					it("AC disconnects and combiner panel", "Ratings, terminations, torque marks.", true),
					it("Point of interconnection", "Breaker or tap per single-line, size verified.", true),
					it("Production meter / CTs", "Installed and oriented per design.", true),
				}},
				{Name: "Grounding and bonding", Items: []seedItemData{
					it("Equipment grounding on racking", "WEEBs, lugs or bonding jumpers per design.", true),
					it("Grounding electrode connection", "GEC landed and labeled.", true),
					it("Module frame bonding", "Bonding path continuous across rows.", false),
				}},
				{Name: "Labels and housekeeping", Items: []seedItemData{
					it("NEC 690 labels and placards", "DC conductors, disconnects, rapid shutdown, PV system placard.", true),
					it("Directory / site map at service", "Shows location of all disconnects.", true),
					it("Roof and site clean", "No debris, offcuts or trash. Drains clear.", true),
				}},
			},
		},

		{
			Name:        "BESS Installation QA",
			Description: "Quality checks for battery energy storage: foundation, enclosure set, clearances, connections, fire protection and labeling.",
			Categories: []seedCategoryData{
				{Name: "Foundation and set", Items: []seedItemData{
					it("Pad dimensions and elevation", "Tape in frame. Matches civil drawings.", true),
					it("Embeds and anchor bolts", "Location and projection per anchorage detail.", true),
					it("Conduit stub-ups", "Location, count and size per drawings.", true),
					it("Enclosure set, level and anchored", "Level check in frame, anchors torqued.", true),
					it("Bollards and vehicle protection", "Installed where exposed to traffic.", true),
				}},
				{Name: "Clearances and fire code", Items: []seedItemData{
					it("Distance to buildings and openings", "Tape to walls, doors, windows and air intakes per fire review.", true),
					it("Distance to property line and other equipment", "Per approved site plan.", true),
					it("Fire access and hydrant", "Fire lane clear, hydrant distance per plan.", true),
					it("Overhead clearance", "No lines or canopy over the enclosure.", true),
				}},
				{Name: "Electrical", Items: []seedItemData{
					it("Enclosure and PCS nameplates", "Model, serial, kW / kWh rating. Close-up readable.", true),
					it("DC connections inside enclosure", "Busbar and cable terminations, torque marks. Qualified personnel only.", true),
					it("AC terminations at PCS / transformer", "Phasing, torque marks, cable supports.", true),
					it("Step-up transformer (if any)", "Nameplate, pad, clearances, oil containment.", true),
					it("Grounding grid / ground ring connections", "Exothermic or compression connections, test wells.", true),
					it("Point of interconnection", "Breaker or switchgear section per single-line.", true),
				}},
				{Name: "Fire detection and safety systems", Items: []seedItemData{
					it("Gas / smoke / heat detection installed", "Device locations per fire protection drawings.", true),
					it("Deflagration venting or exhaust", "Vent panels or exhaust fans installed and unobstructed.", true),
					it("Suppression system (if specified)", "Agent cylinders, nozzles, tags.", true),
					it("Fire alarm panel tie-in", "FACP connection and monitoring labeled.", true),
					it("Emergency stop", "Location, label, protected from accidental press.", true),
				}},
				{Name: "Thermal and controls", Items: []seedItemData{
					it("HVAC / liquid cooling units", "Installed, condensate routed, filters in.", true),
					it("Controls and communications", "EMS, network drop, cellular antenna.", true),
				}},
				{Name: "Labels and signage", Items: []seedItemData{
					it("ESS hazard placards", "Per NFPA 855 / IFC: hazard markings, emergency contact.", true),
					it("Arc flash and shock labels", "On enclosures and PCS.", true),
					it("Site directory updated", "Shows BESS location and disconnects.", true),
				}},
			},
		},

		{
			Name:        "Pre-Energization & Commissioning",
			Description: "Readiness and test record for energizing a PV, BESS or PV + BESS system. Attach test reports as photos.",
			Categories: []seedCategoryData{
				{Name: "Mechanical completion", Items: []seedItemData{
					it("Punch items closed that block energization", "List any open items in notes.", false),
					it("All covers and dead-fronts installed", "", true),
					it("Labels and placards complete", "", true),
					it("Final electrical inspection passed", "AHJ sign-off or green tag.", true),
				}},
				{Name: "PV tests", Items: []seedItemData{
					it("Insulation resistance (megger) results", "Per string or feeder. Photo of the report.", true),
					it("String Voc and polarity", "Within expected range, polarity confirmed.", true),
					it("Continuity of grounding", "Ground path verified.", false),
					it("Inverter startup and production", "Inverter online, output matches irradiance.", true),
					it("Rapid shutdown function test", "Initiated and verified.", false),
				}},
				{Name: "BESS tests", Items: []seedItemData{
					it("Vendor commissioning checklist complete", "Photo of signed vendor checklist.", true),
					it("Charge and discharge test", "Rated power both directions, results recorded.", true),
					it("Operating modes verified", "Peak shaving, backup, export limit as designed.", false),
					it("Fire detection and E-stop functional test", "Alarms reach FACP, E-stop trips system.", false),
					it("Thermal system running", "HVAC / cooling within setpoints.", false),
				}},
				{Name: "Utility and handover", Items: []seedItemData{
					it("Utility witness test (if required)", "Date and witness name in notes.", false),
					it("Permission to operate received", "PTO letter on file.", true),
					it("Monitoring online", "Production, battery and alarms visible in the portal.", true),
					it("Meter readings at energization", "Utility and production meter displays.", true),
				}},
			},
		},

		{
			Name:        "Substantial Completion & Closeout",
			Description: "Final walk, punch list and turnover package for handing a PV or BESS project to the customer.",
			Categories: []seedCategoryData{
				{Name: "Final walk", Items: []seedItemData{
					it("Array / equipment overall photos", "Wide shots of the finished system from each side.", true),
					it("Equipment pads and enclosures", "Finished condition, doors closed and locked.", true),
					it("Roof restored and clean (rooftop)", "Walkway pads, drains clear, no debris.", true),
					it("Site restoration", "Landscaping, pavement patches, trenches restored.", true),
					it("Fencing, gates and signage", "Complete and secure.", true),
				}},
				{Name: "Punch list", Items: []seedItemData{
					it("Punch list issued to subcontractors", "Count and due date in notes.", false),
					it("Punch list items closed", "Photo of each corrected item as an added item if needed.", false),
				}},
				{Name: "Turnover package", Items: []seedItemData{
					it("As-built drawings", "Redlines incorporated.", false),
					it("O&M manuals and equipment data sheets", "", false),
					it("Warranties registered", "Modules, inverters, BESS, roof (if affected).", false),
					it("Test and commissioning reports", "", false),
					it("Spare parts and keys handed over", "", true),
					it("Customer training completed", "Attendees and date in notes.", false),
					it("Substantial completion certificate signed", "", true),
				}},
			},
		},
	}
}

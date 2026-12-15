package providers

// The Nifty 500, the India screener's universe with an Upstox key: each stock's NSE symbol, ISIN (Upstox's
// instrument key is NSE_EQ|<ISIN>), industry and name, from NSE's published list
// https://archives.nseindia.com/content/indices/ind_nifty500list.csv as it was on 2026-12-16. NSE reviews the
// index twice a year (March and September); docs/data-sources.md says how a maintainer brings this up to date.

// nifty500Date is the day the list was copied.
const nifty500Date = "2026-12-16"

// nifty500 is "SYMBOL|ISIN|Industry|Company name" a line.
const nifty500 = `360ONE|INE466L01038|Financial Services|360 ONE WAM Ltd.
ABB|INE117A01022|Capital Goods|ABB India Ltd.
ACC|INE012A01025|Construction Materials|ACC Ltd.
ACMESOLAR|INE622W01025|Power|ACME Solar Holdings Ltd.
AIAENG|INE212H01026|Capital Goods|AIA Engineering Ltd.
APLAPOLLO|INE702C01027|Capital Goods|APL Apollo Tubes Ltd.
AUBANK|INE949L01017|Financial Services|AU Small Finance Bank Ltd.
AWL|INE699H01024|Fast Moving Consumer Goods|AWL Agri Business Ltd.
AADHARHFC|INE883F01010|Financial Services|Aadhar Housing Finance Ltd.
AARTIIND|INE769A01020|Chemicals|Aarti Industries Ltd.
AAVAS|INE216P01012|Financial Services|Aavas Financiers Ltd.
ABBOTINDIA|INE358A01014|Healthcare|Abbott India Ltd.
ACE|INE731H01025|Capital Goods|Action Construction Equipment Ltd.
ACUTAAS|INE00FF01025|Healthcare|Acutaas Chemicals Ltd.
ADANIENSOL|INE931S01010|Power|Adani Energy Solutions Ltd.
ADANIENT|INE423A01024|Metals & Mining|Adani Enterprises Ltd.
ADANIGREEN|INE364U01010|Power|Adani Green Energy Ltd.
ADANIPORTS|INE742F01042|Services|Adani Ports and Special Economic Zone Ltd.
ADANIPOWER|INE814H01029|Power|Adani Power Ltd.
ATGL|INE399L01023|Oil Gas & Consumable Fuels|Adani Total Gas Ltd.
ABCAPITAL|INE674K01013|Financial Services|Aditya Birla Capital Ltd.
ABREL|INE055A01016|Realty|Aditya Birla Real Estate Ltd.
ABSLAMC|INE404A01024|Financial Services|Aditya Birla Sun Life AMC Ltd.
CPPLUS|INE819V01029|Capital Goods|Aditya Infotech Ltd.
AEGISLOG|INE208C01025|Oil Gas & Consumable Fuels|Aegis Logistics Ltd.
AEGISVOPAK|INE0INX01018|Oil Gas & Consumable Fuels|Aegis Vopak Terminals Ltd.
AETHER|INE0BWX01014|Chemicals|Aether Industries Ltd.
AFCONS|INE101I01011|Construction|Afcons Infrastructure Ltd.
AFFLE|INE00WC01027|Information Technology|Affle 3i Ltd.
AJANTPHARM|INE031B01049|Healthcare|Ajanta Pharmaceuticals Ltd.
ALKEM|INE540L01014|Healthcare|Alkem Laboratories Ltd.
ABDL|INE552Z01027|Fast Moving Consumer Goods|Allied Blenders and Distillers Ltd.
ARE&M|INE885A01032|Automobile and Auto Components|Amara Raja Energy & Mobility Ltd.
AMBER|INE371P01015|Consumer Durables|Amber Enterprises India Ltd.
AMBUJACEM|INE079A01024|Construction Materials|Ambuja Cements Ltd.
ANANDRATHI|INE463V01026|Financial Services|Anand Rathi Wealth Ltd.
ANANTRAJ|INE242C01024|Realty|Anant Raj Ltd.
ANGELONE|INE732I01021|Financial Services|Angel One Ltd.
ANTHEM|INE0CZ201020|Healthcare|Anthem Biosciences Ltd.
ANURAS|INE930P01018|Chemicals|Anupam Rasayan India Ltd.
APARINDS|INE372A01015|Capital Goods|Apar Industries Ltd.
APOLLOHOSP|INE437A01024|Healthcare|Apollo Hospitals Enterprise Ltd.
APOLLOTYRE|INE438A01022|Automobile and Auto Components|Apollo Tyres Ltd.
APTUS|INE852O01025|Financial Services|Aptus Value Housing Finance India Ltd.
ASAHIINDIA|INE439A01020|Automobile and Auto Components|Asahi India Glass Ltd.
ASHOKLEY|INE208A01029|Capital Goods|Ashok Leyland Ltd.
ASIANPAINT|INE021A01026|Consumer Durables|Asian Paints Ltd.
ASTERDM|INE914M01019|Healthcare|Aster DM Quality Care Ltd.
ASTRAL|INE006I01046|Capital Goods|Astral Ltd.
ATHERENERG|INE0LEZ01016|Automobile and Auto Components|Ather Energy Ltd.
ATUL|INE100A01010|Chemicals|Atul Ltd.
AUROPHARMA|INE406A01037|Healthcare|Aurobindo Pharma Ltd.
AIIL|INE206F01022|Financial Services|Authum Investment & Infrastructure Ltd.
AVANTIFEED|INE871C01038|Fast Moving Consumer Goods|Avanti Feeds Ltd.
DMART|INE192R01011|Consumer Services|Avenue Supermarts Ltd.
AXISBANK|INE238A01034|Financial Services|Axis Bank Ltd.
AZAD|INE02IJ01035|Capital Goods|Azad Engineering Ltd.
BEML|INE258A01024|Capital Goods|BEML Ltd.
BLS|INE153T01027|Consumer Services|BLS International Services Ltd.
BSE|INE118H01025|Financial Services|BSE Ltd.
BAGMANE|INE2OVN25015|Realty|Bagmane Prime Office REIT
BAJAJ-AUTO|INE917I01010|Automobile and Auto Components|Bajaj Auto Ltd.
BAJFINANCE|INE296A01032|Financial Services|Bajaj Finance Ltd.
BAJAJFINSV|INE918I01026|Financial Services|Bajaj Finserv Ltd.
BAJAJHLDNG|INE118A01012|Financial Services|Bajaj Holdings & Investment Ltd.
BAJAJHFL|INE377Y01014|Financial Services|Bajaj Housing Finance Ltd.
BALKRISIND|INE787D01026|Automobile and Auto Components|Balkrishna Industries Ltd.
BALRAMCHIN|INE119A01028|Fast Moving Consumer Goods|Balrampur Chini Mills Ltd.
BANDHANBNK|INE545U01014|Financial Services|Bandhan Bank Ltd.
BANKBARODA|INE028A01039|Financial Services|Bank of Baroda
BANKINDIA|INE084A01016|Financial Services|Bank of India
MAHABANK|INE457A01014|Financial Services|Bank of Maharashtra
BATAINDIA|INE176A01028|Consumer Durables|Bata India Ltd.
BELRISE|INE894V01022|Automobile and Auto Components|Belrise Industries Ltd.
BERGEPAINT|INE463A01038|Consumer Durables|Berger Paints India Ltd.
BHARATCOAL|INE05XR01022|Oil Gas & Consumable Fuels|Bharat Coking Coal Ltd.
BDL|INE171Z01026|Capital Goods|Bharat Dynamics Ltd.
BEL|INE263A01024|Capital Goods|Bharat Electronics Ltd.
BHARATFORG|INE465A01025|Automobile and Auto Components|Bharat Forge Ltd.
BHEL|INE257A01026|Capital Goods|Bharat Heavy Electricals Ltd.
BPCL|INE029A01011|Oil Gas & Consumable Fuels|Bharat Petroleum Corporation Ltd.
BHARTIARTL|INE397D01024|Telecommunication|Bharti Airtel Ltd.
BHARTIHEXA|INE343G01021|Telecommunication|Bharti Hexacom Ltd.
GROWW|INE0HOQ01053|Financial Services|Billionbrains Garage Ventures Ltd.
BIOCON|INE376G01013|Healthcare|Biocon Ltd.
BSOFT|INE836A01035|Information Technology|Birlasoft Ltd.
BBOX|INE676A01027|Information Technology|Black Box Ltd.
BLUESTARCO|INE472A01039|Consumer Durables|Blue Star Ltd.
BOSCHLTD|INE323A01026|Automobile and Auto Components|Bosch Ltd.
FIRSTCRY|INE02RE01045|Consumer Services|Brainbees Solutions Ltd.
BRIGADE|INE791I01019|Realty|Brigade Enterprises Ltd.
BRITANNIA|INE216A01030|Fast Moving Consumer Goods|Britannia Industries Ltd.
BIRET|INE0FDU25010|Realty|Brookfield India Real Estate Trust
CCL|INE421D01022|Fast Moving Consumer Goods|CCL Products (I) Ltd.
CESC|INE486A01021|Power|CESC Ltd.
CGPOWER|INE067A01029|Capital Goods|CG Power and Industrial Solutions Ltd.
CIEINDIA|INE536H01010|Automobile and Auto Components|CIE Automotive India Ltd.
CRISIL|INE007A01025|Financial Services|CRISIL Ltd.
CANFINHOME|INE477A01020|Financial Services|Can Fin Homes Ltd.
CANBK|INE476A01022|Financial Services|Canara Bank
CANHLIFE|INE01TY01017|Financial Services|Canara HSBC Life Insurance Company Ltd.
CAPLIPOINT|INE475E01026|Healthcare|Caplin Point Laboratories Ltd.
CGCL|INE180C01042|Financial Services|Capri Global Capital Ltd.
CARBORUNIV|INE120A01034|Capital Goods|Carborundum Universal Ltd.
CARTRADE|INE290S01011|Consumer Services|Cartrade Tech Ltd.
CASTROLIND|INE172A01027|Oil Gas & Consumable Fuels|Castrol India Ltd.
CEATLTD|INE482A01020|Automobile and Auto Components|Ceat Ltd.
CEMPRO|INE686A01026|Construction|Cemindia Projects Ltd.
CENTRALBK|INE483A01010|Financial Services|Central Bank of India
CDSL|INE736A01011|Financial Services|Central Depository Services (India) Ltd.
CMPDI|INE05HV01027|Services|Central Mine Planning & Design Institute Ltd.
CHAMBLFERT|INE085A01013|Chemicals|Chambal Fertilizers & Chemicals Ltd.
CHENNPETRO|INE178A01016|Oil Gas & Consumable Fuels|Chennai Petroleum Corporation Ltd.
CHOICEIN|INE102B01014|Financial Services|Choice International Ltd.
CHOLAHLDNG|INE149A01033|Financial Services|Cholamandalam Financial Holdings Ltd.
CHOLAFIN|INE121A01024|Financial Services|Cholamandalam Investment and Finance Company Ltd.
CIPLA|INE059A01026|Healthcare|Cipla Ltd.
CUB|INE491A01021|Financial Services|City Union Bank Ltd.
CLEANMAX|INE647U01026|Power|Clean Max Enviro Energy Solutions Ltd.
CLEAN|INE227W01023|Chemicals|Clean Science and Technology Ltd.
COALINDIA|INE522F01014|Oil Gas & Consumable Fuels|Coal India Ltd.
COCHINSHIP|INE704P01025|Capital Goods|Cochin Shipyard Ltd.
COFORGE|INE591G01025|Information Technology|Coforge Ltd.
COHANCE|INE03QK01018|Healthcare|Cohance Lifesciences Ltd.
COLPAL|INE259A01022|Fast Moving Consumer Goods|Colgate Palmolive (India) Ltd.
CAMS|INE596I01020|Financial Services|Computer Age Management Services Ltd.
CONCORDBIO|INE338H01029|Healthcare|Concord Biotech Ltd.
CONCOR|INE111A01025|Services|Container Corporation of India Ltd.
COROMANDEL|INE169A01031|Chemicals|Coromandel International Ltd.
CRAFTSMAN|INE00LO01017|Automobile and Auto Components|Craftsman Automation Ltd.
CREDITACC|INE741K01010|Financial Services|CreditAccess Grameen Ltd.
CROMPTON|INE299U01018|Consumer Durables|Crompton Greaves Consumer Electricals Ltd.
CUMMINSIND|INE298A01020|Capital Goods|Cummins India Ltd.
CUPID|INE509F01029|Fast Moving Consumer Goods|Cupid Ltd.
CYIENT|INE136B01020|Information Technology|Cyient Ltd.
DLF|INE271C01023|Realty|DLF Ltd.
DOMS|INE321T01012|Fast Moving Consumer Goods|DOMS Industries Ltd.
DABUR|INE016A01026|Fast Moving Consumer Goods|Dabur India Ltd.
DALBHARAT|INE00R701025|Construction Materials|Dalmia Bharat Ltd.
DATAPATTNS|INE0IX101010|Capital Goods|Data Patterns (India) Ltd.
DEEPAKFERT|INE501A01019|Chemicals|Deepak Fertilisers & Petrochemicals Corp. Ltd.
DEEPAKNTR|INE288B01029|Chemicals|Deepak Nitrite Ltd.
DELHIVERY|INE148O01028|Services|Delhivery Ltd.
DEVYANI|INE872J01023|Consumer Services|Devyani International Ltd.
DIVISLAB|INE361B01024|Healthcare|Divi's Laboratories Ltd.
DIXON|INE935N01020|Consumer Durables|Dixon Technologies (India) Ltd.
LALPATHLAB|INE600L01024|Healthcare|Dr. Lal Path Labs Ltd.
DRREDDY|INE089A01031|Healthcare|Dr. Reddy's Laboratories Ltd.
EIDPARRY|INE126A01031|Fast Moving Consumer Goods|E.I.D. Parry (India) Ltd.
EIHOTEL|INE230A01023|Consumer Services|EIH Ltd.
EMBASSY|INE041025011|Realty|EMBASSY OFFICE PARKS REIT
EICHERMOT|INE066A01021|Automobile and Auto Components|Eicher Motors Ltd.
ELECON|INE205B01031|Capital Goods|Elecon Engineering Co. Ltd.
ELGIEQUIP|INE285A01027|Capital Goods|Elgi Equipments Ltd.
EMAMILTD|INE548C01032|Fast Moving Consumer Goods|Emami Ltd.
EMCURE|INE168P01015|Healthcare|Emcure Pharmaceuticals Ltd.
EMMVEE|INE1C6T01020|Capital Goods|Emmvee Photovoltaic Power Ltd.
ENDURANCE|INE913H01037|Automobile and Auto Components|Endurance Technologies Ltd.
ENGINERSIN|INE510A01028|Construction|Engineers India Ltd.
ESCORTS|INE042A01014|Capital Goods|Escorts Kubota Ltd.
ETERNAL|INE758T01015|Consumer Services|Eternal Ltd.
EXIDEIND|INE302A01020|Automobile and Auto Components|Exide Industries Ltd.
NYKAA|INE388Y01029|Consumer Services|FSN E-Commerce Ventures Ltd.
FEDERALBNK|INE171A01029|Financial Services|Federal Bank Ltd.
FACT|INE188A01015|Chemicals|Fertilisers and Chemicals Travancore Ltd.
FINCABLES|INE235A01022|Capital Goods|Finolex Cables Ltd.
FSL|INE684F01012|Services|Firstsource Solutions Ltd.
FIVESTAR|INE128S01021|Financial Services|Five-Star Business Finance Ltd.
FORCEMOT|INE451A01017|Automobile and Auto Components|Force Motors Ltd.
FORTIS|INE061F01013|Healthcare|Fortis Healthcare Ltd.
FRACTAL|INE212S01015|Information Technology|Fractal Analytics Ltd.
GAIL|INE129A01019|Oil Gas & Consumable Fuels|GAIL (India) Ltd.
GVT&D|INE200A01026|Capital Goods|GE Vernova T&D India Ltd.
GMRAIRPORT|INE776C01039|Services|GMR Airports Ltd.
GABRIEL|INE524A01029|Automobile and Auto Components|Gabriel India Ltd.
GALLANTT|INE297H01019|Capital Goods|Gallantt Ispat Ltd.
GRSE|INE382Z01011|Capital Goods|Garden Reach Shipbuilders & Engineers Ltd.
GICRE|INE481Y01014|Financial Services|General Insurance Corporation of India
GILLETTE|INE322A01010|Fast Moving Consumer Goods|Gillette India Ltd.
GLAND|INE068V01023|Healthcare|Gland Pharma Ltd.
GLAXO|INE159A01016|Healthcare|Glaxosmithkline Pharmaceuticals Ltd.
GLENMARK|INE935A01035|Healthcare|Glenmark Pharmaceuticals Ltd.
MEDANTA|INE474Q01031|Healthcare|Global Health Ltd.
GPIL|INE177H01039|Capital Goods|Godawari Power & Ispat Ltd.
GODFRYPHLP|INE260B01028|Fast Moving Consumer Goods|Godfrey Phillips India Ltd.
GODREJCP|INE102D01028|Fast Moving Consumer Goods|Godrej Consumer Products Ltd.
GODREJIND|INE233A01035|Diversified|Godrej Industries Ltd.
GODREJPROP|INE484J01027|Realty|Godrej Properties Ltd.
GRANULES|INE101D01020|Healthcare|Granules India Ltd.
GRAPHITE|INE371A01025|Capital Goods|Graphite India Ltd.
GRASIM|INE047A01021|Construction Materials|Grasim Industries Ltd.
GRAVITA|INE024L01027|Metals & Mining|Gravita India Ltd.
GESHIP|INE017A01032|Services|Great Eastern Shipping Co. Ltd.
FLUOROCHEM|INE09N301011|Chemicals|Gujarat Fluorochemicals Ltd.
GMDCLTD|INE131A01031|Metals & Mining|Gujarat Mineral Development Corporation Ltd.
HBLENGINE|INE292B01021|Capital Goods|HBL Engineering Ltd.
HCLTECH|INE860A01027|Information Technology|HCL Technologies Ltd.
HDBFS|INE756I01012|Financial Services|HDB Financial Services Ltd.
HDFCAMC|INE127D01025|Financial Services|HDFC Asset Management Company Ltd.
HDFCBANK|INE040A01034|Financial Services|HDFC Bank Ltd.
HDFCLIFE|INE795G01014|Financial Services|HDFC Life Insurance Company Ltd.
HEGAM|INE545A01024|Capital Goods|HEG Advanced Materials Ltd.
HFCL|INE548A01028|Telecommunication|HFCL Ltd.
HAVELLS|INE176B01034|Consumer Durables|Havells India Ltd.
HEROMOTOCO|INE158A01026|Automobile and Auto Components|Hero MotoCorp Ltd.
HEXT|INE093A01041|Information Technology|Hexaware Technologies Ltd.
HSCL|INE019C01026|Chemicals|Himadri Speciality Chemical Ltd.
HINDALCO|INE038A01020|Metals & Mining|Hindalco Industries Ltd.
HAL|INE066F01020|Capital Goods|Hindustan Aeronautics Ltd.
HINDCOPPER|INE531E01026|Metals & Mining|Hindustan Copper Ltd.
HINDPETRO|INE094A01015|Oil Gas & Consumable Fuels|Hindustan Petroleum Corporation Ltd.
HINDUNILVR|INE030A01027|Fast Moving Consumer Goods|Hindustan Unilever Ltd.
HINDZINC|INE267A01025|Metals & Mining|Hindustan Zinc Ltd.
POWERINDIA|INE07Y701011|Capital Goods|Hitachi Energy India Ltd.
HOMEFIRST|INE481N01025|Financial Services|Home First Finance Company India Ltd.
HONASA|INE0J5401028|Fast Moving Consumer Goods|Honasa Consumer Ltd.
HONAUT|INE671A01010|Capital Goods|Honeywell Automation India Ltd.
HUDCO|INE031A01017|Financial Services|Housing & Urban Development Corporation Ltd.
HYUNDAI|INE0V6F01027|Automobile and Auto Components|Hyundai Motor India Ltd.
ICICIBANK|INE090A01021|Financial Services|ICICI Bank Ltd.
ICICILIFE|INE726G01019|Financial Services|ICICI Life Insurance Ltd.
ICICIGI|INE765G01017|Financial Services|ICICI Lombard General Insurance Company Ltd.
ICICIAMC|INE346A01027|Financial Services|ICICI Prudential Asset Management Company Ltd.
IDBI|INE008A01015|Financial Services|IDBI Bank Ltd.
IDFCFIRSTB|INE092T01019|Financial Services|IDFC First Bank Ltd.
IFCI|INE039A01010|Financial Services|IFCI Ltd.
IIFL|INE530B01024|Financial Services|IIFL Finance Ltd.
INOXINDIA|INE616N01034|Capital Goods|INOX India Ltd.
IRB|INE821I01022|Construction|IRB Infrastructure Developers Ltd.
IRCON|INE962Y01021|Construction|IRCON International Ltd.
ITCHOTELS|INE379A01028|Consumer Services|ITC Hotels Ltd.
ITC|INE154A01025|Fast Moving Consumer Goods|ITC Ltd.
ITI|INE248A01017|Telecommunication|ITI Ltd.
INDIACEM|INE383A01012|Construction Materials|India Cements Ltd.
INDIAMART|INE933S01016|Consumer Services|Indiamart Intermesh Ltd.
INDIANB|INE562A01011|Financial Services|Indian Bank
IEX|INE022Q01020|Financial Services|Indian Energy Exchange Ltd.
INDHOTEL|INE053A01029|Consumer Services|Indian Hotels Co. Ltd.
IOC|INE242A01010|Oil Gas & Consumable Fuels|Indian Oil Corporation Ltd.
IOB|INE565A01014|Financial Services|Indian Overseas Bank
IRCTC|INE335Y01020|Consumer Services|Indian Railway Catering And Tourism Corporation Ltd.
IRFC|INE053F01010|Financial Services|Indian Railway Finance Corporation Ltd.
IREDA|INE202E01016|Financial Services|Indian Renewable Energy Development Agency Ltd.
IGL|INE203G01027|Oil Gas & Consumable Fuels|Indraprastha Gas Ltd.
INDUSTOWER|INE121J01017|Telecommunication|Indus Towers Ltd.
INDUSINDBK|INE095A01012|Financial Services|IndusInd Bank Ltd.
NAUKRI|INE663F01032|Consumer Services|Info Edge (India) Ltd.
INFY|INE009A01021|Information Technology|Infosys Ltd.
INOXWIND|INE066P01011|Capital Goods|Inox Wind Ltd.
INTELLECT|INE306R01017|Information Technology|Intellect Design Arena Ltd.
INDIGO|INE646L01027|Services|InterGlobe Aviation Ltd.
IGIL|INE0Q9301021|Services|International Gemological Institute Ltd.
IKS|INE115Q01022|Information Technology|Inventurus Knowledge Solutions Ltd.
IPCALAB|INE571A01038|Healthcare|Ipca Laboratories Ltd.
JKCEMENT|INE823G01014|Construction Materials|J.K. Cement Ltd.
JBMA|INE927D01051|Automobile and Auto Components|JBM Auto Ltd.
JKTYRE|INE573A01042|Automobile and Auto Components|JK Tyre & Industries Ltd.
JMFINANCIL|INE780C01023|Financial Services|JM Financial Ltd.
JSWCEMENT|INE718I01012|Construction Materials|JSW Cement Ltd.
JSWENERGY|INE121E01018|Power|JSW Energy Ltd.
JSWINFRA|INE880J01026|Services|JSW Infrastructure Ltd.
JSWSTEEL|INE019A01038|Metals & Mining|JSW Steel Ltd.
JAINREC|INE0YD401026|Metals & Mining|Jain Resource Recycling Ltd.
JPPOWER|INE351F01018|Power|Jaiprakash Power Ventures Ltd.
J&KBANK|INE168A01041|Financial Services|Jammu & Kashmir Bank Ltd.
JINDALSAW|INE324A01032|Capital Goods|Jindal Saw Ltd.
JSL|INE220G01021|Metals & Mining|Jindal Stainless Ltd.
JINDALSTEL|INE749A01030|Metals & Mining|Jindal Steel Ltd.
JIOFIN|INE758E01017|Financial Services|Jio Financial Services Ltd.
JUBLFOOD|INE797F01020|Consumer Services|Jubilant Foodworks Ltd.
JUBLINGREA|INE0BY001018|Chemicals|Jubilant Ingrevia Ltd.
JWL|INE209L01016|Capital Goods|Jupiter Wagons Ltd.
JYOTICNC|INE980O01024|Capital Goods|Jyoti CNC Automation Ltd.
KPRMILL|INE930H01031|Textiles|K.P.R. Mill Ltd.
KEI|INE878B01027|Capital Goods|KEI Industries Ltd.
KPITTECH|INE04I401011|Information Technology|KPIT Technologies Ltd.
KSB|INE999A01023|Capital Goods|KSB Ltd.
KAJARIACER|INE217B01036|Consumer Durables|Kajaria Ceramics Ltd.
KPIL|INE220B01022|Construction|Kalpataru Projects International Ltd.
KALYANKJIL|INE303R01014|Consumer Durables|Kalyan Jewellers India Ltd.
KARURVYSYA|INE036D01028|Financial Services|Karur Vysya Bank Ltd.
KAYNES|INE918Z01012|Capital Goods|Kaynes Technology India Ltd.
KEC|INE389H01022|Construction|Kec International Ltd.
KFINTECH|INE138Y01010|Financial Services|Kfin Technologies Ltd.
KIRLOSBROS|INE732A01036|Capital Goods|Kirloskar Brothers Ltd.
KIRLOSENG|INE146L01010|Capital Goods|Kirloskar Oil Eng Ltd.
KOTAKBANK|INE237A01036|Financial Services|Kotak Mahindra Bank Ltd.
KIMS|INE967H01025|Healthcare|Krishna Institute of Medical Sciences Ltd.
LTF|INE498L01015|Financial Services|L&T Finance Ltd.
LTTS|INE010V01017|Information Technology|L&T Technology Services Ltd.
LGEINDIA|INE324D01010|Consumer Durables|LG Electronics India Ltd.
LICHSGFIN|INE115A01026|Financial Services|LIC Housing Finance Ltd.
LTFOODS|INE818H01020|Fast Moving Consumer Goods|LT Foods Ltd.
LTM|INE214T01019|Information Technology|LTM Ltd.
LT|INE018A01030|Construction|Larsen & Toubro Ltd.
LAURUSLABS|INE947Q01028|Healthcare|Laurus Labs Ltd.
LEMONTREE|INE970X01018|Consumer Services|Lemon Tree Hotels Ltd.
LENSKART|INE956O01016|Consumer Services|Lenskart Solutions Ltd.
LICI|INE0J1Y01017|Financial Services|Life Insurance Corporation of India
LINDEINDIA|INE473A01011|Chemicals|Linde India Ltd.
LLOYDSME|INE281B01032|Metals & Mining|Lloyds Metals And Energy Ltd.
LODHA|INE670K01029|Realty|Lodha Developers Ltd.
LUPIN|INE326A01037|Healthcare|Lupin Ltd.
MMTC|INE123F01029|Services|MMTC Ltd.
MRF|INE883A01011|Automobile and Auto Components|MRF Ltd.
MTARTECH|INE864I01014|Capital Goods|MTAR Technologies Ltd.
MGL|INE002S01010|Oil Gas & Consumable Fuels|Mahanagar Gas Ltd.
M&MFIN|INE774D01024|Financial Services|Mahindra & Mahindra Financial Services Ltd.
M&M|INE101A01026|Automobile and Auto Components|Mahindra & Mahindra Ltd.
MANAPPURAM|INE522D01027|Financial Services|Manappuram Finance Ltd.
MRPL|INE103A01014|Oil Gas & Consumable Fuels|Mangalore Refinery & Petrochemicals Ltd.
MANKIND|INE634S01028|Healthcare|Mankind Pharma Ltd.
MARICO|INE196A01026|Fast Moving Consumer Goods|Marico Ltd.
MARUTI|INE585B01010|Automobile and Auto Components|Maruti Suzuki India Ltd.
MFSL|INE180A01020|Financial Services|Max Financial Services Ltd.
MAXHEALTH|INE027H01010|Healthcare|Max Healthcare Institute Ltd.
MAZDOCK|INE249Z01020|Capital Goods|Mazagoan Dock Shipbuilders Ltd.
MEESHO|INE0VDM01015|Consumer Services|Meesho Ltd.
MINDACORP|INE842C01021|Automobile and Auto Components|Minda Corporation Ltd.
MSUMI|INE0FS801015|Automobile and Auto Components|Motherson Sumi Wiring India Ltd.
MOTILALOFS|INE338I01027|Financial Services|Motilal Oswal Financial Services Ltd.
MPHASIS|INE356A01018|Information Technology|MphasiS Ltd.
MCX|INE745G01043|Financial Services|Multi Commodity Exchange of India Ltd.
MUTHOOTFIN|INE414G01012|Financial Services|Muthoot Finance Ltd.
NATCOPHARM|INE987B01026|Healthcare|NATCO Pharma Ltd.
NBCC|INE095N01031|Construction|NBCC (India) Ltd.
NCC|INE868B01028|Construction|NCC Ltd.
NHPC|INE848E01016|Power|NHPC Ltd.
NLCINDIA|INE589A01014|Power|NLC India Ltd.
NMDC|INE584A01023|Metals & Mining|NMDC Ltd.
NSLNISP|INE0NNS01018|Metals & Mining|NMDC Steel Ltd.
NTPCGREEN|INE0ONG01011|Power|NTPC Green Energy Ltd.
NTPC|INE733E01010|Power|NTPC Ltd.
NH|INE410P01011|Healthcare|Narayana Hrudayalaya Ltd.
NATIONALUM|INE139A01034|Metals & Mining|National Aluminium Co. Ltd.
NAVA|INE725A01030|Power|Nava Ltd.
NAVINFLUOR|INE048G01026|Chemicals|Navin Fluorine International Ltd.
NESTLEIND|INE239A01024|Fast Moving Consumer Goods|Nestle India Ltd.
NETWEB|INE0NT901020|Information Technology|Netweb Technologies India Ltd.
NEULANDLAB|INE794A01010|Healthcare|Neuland Laboratories Ltd.
NAM-INDIA|INE298J01013|Financial Services|Nippon Life India Asset Management Ltd.
NUVAMA|INE531F01023|Financial Services|Nuvama Wealth Management Ltd.
NUVOCO|INE118D01016|Construction Materials|Nuvoco Vistas Corporation Ltd.
OBEROIRLTY|INE093I01010|Realty|Oberoi Realty Ltd.
ONGC|INE213A01029|Oil Gas & Consumable Fuels|Oil & Natural Gas Corporation Ltd.
OIL|INE274J01014|Oil Gas & Consumable Fuels|Oil India Ltd.
OLAELEC|INE0LXG01040|Automobile and Auto Components|Ola Electric Mobility Ltd.
OLECTRA|INE260D01016|Automobile and Auto Components|Olectra Greentech Ltd.
PAYTM|INE982J01020|Financial Services|One 97 Communications Ltd.
ONESOURCE|INE013P01021|Healthcare|Onesource Specialty Pharma Ltd.
OFSS|INE881D01027|Information Technology|Oracle Financial Services Software Ltd.
POLICYBZR|INE417T01026|Financial Services|PB Fintech Ltd.
PCBL|INE602A01031|Chemicals|PCBL Chemical Ltd.
PGEL|INE457L01029|Consumer Durables|PG Electroplast Ltd.
PIIND|INE603J01030|Chemicals|PI Industries Ltd.
PNBHOUSING|INE572E01012|Financial Services|PNB Housing Finance Ltd.
PTCIL|INE596F01018|Capital Goods|PTC Industries Ltd.
PVRINOX|INE191H01014|Media Entertainment & Publication|PVR INOX Ltd.
PAGEIND|INE761H01022|Textiles|Page Industries Ltd.
PARADEEP|INE088F01024|Chemicals|Paradeep Phosphates Ltd.
PATANJALI|INE619A01035|Fast Moving Consumer Goods|Patanjali Foods Ltd.
PERSISTENT|INE262H01021|Information Technology|Persistent Systems Ltd.
PETRONET|INE347G01014|Oil Gas & Consumable Fuels|Petronet LNG Ltd.
PHOENIXLTD|INE211B01039|Realty|Phoenix Mills Ltd.
PWL|INE0LP301011|Consumer Services|Physicswallah Ltd.
PIDILITIND|INE318A01026|Chemicals|Pidilite Industries Ltd.
PINELABS|INE15B701018|Financial Services|Pine Labs Ltd.
PIRAMALFIN|INE202B01038|Financial Services|Piramal Finance Ltd.
PPLPHARMA|INE0DK501011|Healthcare|Piramal Pharma Ltd.
POLYMED|INE205C01021|Healthcare|Poly Medicure Ltd.
POLYCAB|INE455K01017|Capital Goods|Polycab India Ltd.
POONAWALLA|INE511C01022|Financial Services|Poonawalla Fincorp Ltd.
PFC|INE134E01011|Financial Services|Power Finance Corporation Ltd.
POWERGRID|INE752E01010|Power|Power Grid Corporation of India Ltd.
PREMIERENE|INE0BS701011|Capital Goods|Premier Energies Ltd.
PRESTIGE|INE811K01011|Realty|Prestige Estates Projects Ltd.
PFOCUS|INE367G01038|Media Entertainment & Publication|Prime Focus Ltd.
PRIVISCL|INE959A01019|Chemicals|Privi Speciality Chemicals Ltd.
PNB|INE160A01022|Financial Services|Punjab National Bank
RRKABEL|INE777K01022|Capital Goods|R R Kabel Ltd.
RBLBANK|INE976G01028|Financial Services|RBL Bank Ltd.
RECLTD|INE020B01018|Financial Services|REC Ltd.
RHIM|INE743M01012|Capital Goods|RHI MAGNESITA INDIA LTD.
RITES|INE320J01015|Construction|RITES Ltd.
RADICO|INE944F01028|Fast Moving Consumer Goods|Radico Khaitan Ltd
RVNL|INE415G01027|Construction|Rail Vikas Nigam Ltd.
RAILTEL|INE0DD101019|Telecommunication|Railtel Corporation Of India Ltd.
RAINBOW|INE961O01016|Healthcare|Rainbow Childrens Medicare Ltd.
RKFORGE|INE399G01023|Automobile and Auto Components|Ramkrishna Forgings Ltd.
REDINGTON|INE891D01026|Services|Redington Ltd.
RELIANCE|INE002A01018|Oil Gas & Consumable Fuels|Reliance Industries Ltd.
RPOWER|INE614G01033|Power|Reliance Power Ltd.
RUBICON|INE506V01022|Healthcare|Rubicon Research Ltd.
SBICARD|INE018E01016|Financial Services|SBI Cards and Payment Services Ltd.
SBILIFE|INE123W01016|Financial Services|SBI Life Insurance Company Ltd.
SJVN|INE002L01015|Power|SJVN Ltd.
SHRIPISTON|INE526E01018|Automobile and Auto Components|SPR Auto Technologies Ltd.
SRF|INE647A01010|Chemicals|SRF Ltd.
SAGILITY|INE0W2G01015|Information Technology|Sagility Ltd.
SAILIFE|INE570L01029|Healthcare|Sai Life Sciences Ltd.
SAMMAANCAP|INE148I01020|Financial Services|Sammaan Capital Ltd.
MOTHERSON|INE775A01035|Automobile and Auto Components|Samvardhana Motherson International Ltd.
SANSERA|INE953O01021|Automobile and Auto Components|Sansera Engineering Ltd.
SARDAEN|INE385C01021|Metals & Mining|Sarda Energy and Minerals Ltd.
SCHAEFFLER|INE513A01022|Automobile and Auto Components|Schaeffler India Ltd.
SCHNEIDER|INE839M01018|Capital Goods|Schneider Electric Infrastructure Ltd.
SCI|INE109A01011|Services|Shipping Corporation of India Ltd.
SHREECEM|INE070A01015|Construction Materials|Shree Cement Ltd.
SHRIRAMFIN|INE721A01047|Financial Services|Shriram Finance Ltd.
SHYAMMETL|INE810G01011|Capital Goods|Shyam Metalics and Energy Ltd.
ENRIN|INE1NPP01017|Capital Goods|Siemens Energy India Ltd.
SIEMENS|INE003A01024|Capital Goods|Siemens Ltd.
SIGNATURE|INE903U01023|Realty|Signatureglobal (India) Ltd.
SOBHA|INE671H01015|Realty|Sobha Ltd.
SOLARINDS|INE343H01029|Chemicals|Solar Industries India Ltd.
SONACOMS|INE073K01018|Automobile and Auto Components|Sona BLW Precision Forgings Ltd.
STARHEALTH|INE575P01011|Financial Services|Star Health and Allied Insurance Company Ltd.
SBIN|INE062A01020|Financial Services|State Bank of India
SAIL|INE114A01011|Metals & Mining|Steel Authority of India Ltd.
STLTECH|INE089C01029|Telecommunication|Sterlite Technologies Ltd.
SUMICHEM|INE258G01013|Chemicals|Sumitomo Chemical India Ltd.
SUNPHARMA|INE044A01036|Healthcare|Sun Pharmaceutical Industries Ltd.
SUNTV|INE424H01027|Media Entertainment & Publication|Sun TV Network Ltd.
SUNDARMFIN|INE660A01013|Financial Services|Sundaram Finance Ltd.
SUPREMEIND|INE195A01028|Capital Goods|Supreme Industries Ltd.
SUZLON|INE040H01021|Capital Goods|Suzlon Energy Ltd.
SWANCORP|INE665A01038|Chemicals|Swan Corp Ltd.
SWIGGY|INE00H001014|Consumer Services|Swiggy Ltd.
SYNGENE|INE398R01022|Healthcare|Syngene International Ltd.
SYRMA|INE0DYJ01015|Capital Goods|Syrma SGS Technology Ltd.
TBOTEK|INE673O01025|Consumer Services|TBO Tek Ltd.
TDPOWERSYS|INE419M01035|Capital Goods|TD Power Systems Ltd.
TVSMOTOR|INE494B01023|Automobile and Auto Components|TVS Motor Company Ltd.
TATACAP|INE976I01016|Financial Services|Tata Capital Ltd.
TATACHEM|INE092A01019|Chemicals|Tata Chemicals Ltd.
TATACOMM|INE151A01013|Telecommunication|Tata Communications Ltd.
TCS|INE467B01029|Information Technology|Tata Consultancy Services Ltd.
TATACONSUM|INE192A01025|Fast Moving Consumer Goods|Tata Consumer Products Ltd.
TATAELXSI|INE670A01012|Information Technology|Tata Elxsi Ltd.
TATAINVEST|INE672A01026|Financial Services|Tata Investment Corporation Ltd.
TMCV|INE1TAE01010|Capital Goods|Tata Motors Ltd.
TMPV|INE155A01022|Automobile and Auto Components|Tata Motors Passenger Vehicles Ltd.
TATAPOWER|INE245A01021|Power|Tata Power Co. Ltd.
TATASTEEL|INE081A01020|Metals & Mining|Tata Steel Ltd.
TATATECH|INE142M01025|Information Technology|Tata Technologies Ltd.
TTML|INE517B01013|Telecommunication|Tata Teleservices (Maharashtra) Ltd.
TECHM|INE669C01036|Information Technology|Tech Mahindra Ltd.
TECHNOE|INE285K01026|Construction|Techno Electric & Engineering Company Ltd.
TEGA|INE011K01018|Capital Goods|Tega Industries Ltd.
TEJASNET|INE010J01012|Telecommunication|Tejas Networks Ltd.
TENNIND|INE19RI01016|Automobile and Auto Components|Tenneco Clean Air India Ltd.
THANGAMAYL|INE085J01014|Consumer Durables|Thangamayil Jewellery Ltd.
NIACL|INE470Y01017|Financial Services|The New India Assurance Company Ltd.
RAMCOCEM|INE331A01037|Construction Materials|The Ramco Cements Ltd.
THERMAX|INE152A01029|Capital Goods|Thermax Ltd.
TIMKEN|INE325A01013|Capital Goods|Timken India Ltd.
TITAGARH|INE615H01020|Capital Goods|Titagarh Rail Systems Ltd.
TITAN|INE280A01028|Consumer Durables|Titan Company Ltd.
TORNTPHARM|INE685A01028|Healthcare|Torrent Pharmaceuticals Ltd.
TORNTPOWER|INE813H01021|Power|Torrent Power Ltd.
TARIL|INE763I01026|Capital Goods|Transformers And Rectifiers (India) Ltd.
TRENT|INE849A01020|Consumer Services|Trent Ltd.
TRIDENT|INE064C01022|Textiles|Trident Ltd.
TRITURBINE|INE152M01016|Capital Goods|Triveni Turbine Ltd.
TIINDIA|INE974X01010|Automobile and Auto Components|Tube Investments of India Ltd.
UCOBANK|INE691A01018|Financial Services|UCO Bank
UNOMINDA|INE405E01023|Automobile and Auto Components|UNO Minda Ltd.
UPL|INE628A01036|Chemicals|UPL Ltd.
UTIAMC|INE094J01016|Financial Services|UTI Asset Management Company Ltd.
ULTRACEMCO|INE481G01011|Construction Materials|UltraTech Cement Ltd.
UNIONBANK|INE692A01016|Financial Services|Union Bank of India
UBL|INE686F01025|Fast Moving Consumer Goods|United Breweries Ltd.
UNITDSPR|INE854D01024|Fast Moving Consumer Goods|United Spirits Ltd.
URBANCO|INE0CAZ01013|Consumer Services|Urban Company Ltd.
USHAMART|INE228A01035|Capital Goods|Usha Martin Ltd.
VTL|INE825A01020|Textiles|Vardhman Textiles Ltd.
VBL|INE200M01039|Fast Moving Consumer Goods|Varun Beverages Ltd.
VAML|INE1CDF01017|Metals & Mining|Vedanta Aluminium Metal Ltd.
VISL|INE1CLE01013|Metals & Mining|Vedanta Iron and Steel Ltd.
VEDL|INE205A01025|Metals & Mining|Vedanta Ltd.
VOGL|INE704J01044|Oil Gas & Consumable Fuels|Vedanta Oil and Gas Ltd.
VEDPOWER|INE694L01019|Power|Vedanta Power Ltd.
VIJAYA|INE043W01024|Healthcare|Vijaya Diagnostic Centre Ltd.
VMM|INE01EA01019|Consumer Services|Vishal Mega Mart Ltd.
IDEA|INE669E01016|Telecommunication|Vodafone Idea Ltd.
VOLTAS|INE226A01021|Consumer Durables|Voltas Ltd.
WAAREEENER|INE377N01017|Capital Goods|Waaree Energies Ltd.
WELCORP|INE191B01025|Capital Goods|Welspun Corp Ltd.
WELSPUNLIV|INE192B01031|Textiles|Welspun Living Ltd.
WHIRLPOOL|INE716A01013|Consumer Durables|Whirlpool of India Ltd.
WIPRO|INE075A01022|Information Technology|Wipro Ltd.
WOCKPHARMA|INE049B01025|Healthcare|Wockhardt Ltd.
YESBANK|INE528G01035|Financial Services|Yes Bank Ltd.
ZFCVINDIA|INE342J01019|Automobile and Auto Components|ZF Commercial Vehicle Control Systems India Ltd.
ZEEL|INE256A01028|Media Entertainment & Publication|Zee Entertainment Enterprises Ltd.
ZENTEC|INE251B01027|Capital Goods|Zen Technologies Ltd.
ZENSARTECH|INE520A01027|Information Technology|Zensar Technolgies Ltd.
ZYDUSLIFE|INE010B01027|Healthcare|Zydus Lifesciences Ltd.
ZYDUSWELL|INE768C01028|Fast Moving Consumer Goods|Zydus Wellness Ltd.
ECLERX|INE738I01010|Services|eClerx Services Ltd.
`

// The website's avatar descriptor rules, run against the page's own script text.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const source = fs.readFileSync(__dirname + '/page.go', 'utf8');
const start = source.indexOf('  var DEFAULT_LOOK');
const end = source.indexOf('  var SVG_NS', start);
assert.ok(start > 0 && end > start, 'avatar parser block not found in page.go');
const context = vm.createContext({});
vm.runInContext(source.slice(start, end) + '\nthis.avatarLook = avatarLook; this.DEFAULT_LOOK = DEFAULT_LOOK;', context);

const art = { fighters: {
  'puppet': { palette: [[100,210,255],[124,242,166]], bonus: ['bonus-ex01'], hat: ['<g/>'],
    gear: { 'scouter-visor': ['<s/>'], 'switch-cap': ['<c/>'] } },
  'puppet-oni': { palette: [[200,32,42],[90,40,120]], hat: ['<g/>'] },
  'puppet-nohat': { palette: [[1,2,3]] },
  'puppet-ronin': { palette: [[131,138,234],[1,1,1]], hat: ['<g/>'], gear: { 'knight-helmet': ['<k/>'] },
    outfits: { '2': { palette: [[131,138,234],[79,200,90]], parts: [''], head: ['<o/>'],
                      gear: { 'pirate-hat': ['<p/>'], 'diving-helmet': ['<d/>'] } } } },
}};
const look = (raw) => JSON.parse(JSON.stringify(context.avatarLook(raw, art)));
const DEFAULT = { body: 'puppet', outfit: '1', gear: null, fill: [100,210,255], outline: null, hat: false };

test('v1: fighter, colour index into its palette, pirate hat', () => {
  assert.deepEqual(look('1:puppet-oni:1:1:pirate-hat'), { body:'puppet-oni', outfit:'1', gear:'pirate-hat', fill:[90,40,120], outline:null, hat:true });
  assert.deepEqual(look('1:puppet-oni:1:0'), { body:'puppet-oni', outfit:'1', gear:null, fill:[200,32,42], outline:null, hat:false });
});

test('colour past the palette draws the first colour; unknown gear is dropped', () => {
  assert.deepEqual(look('1:puppet-oni:1:9:top-hat'), { body:'puppet-oni', outfit:'1', gear:null, fill:[200,32,42], outline:null, hat:false });
  assert.equal(look('1:puppet-nohat:1:0:pirate-hat').hat, false); // no hat art for that body
});

test('v2 EX01 on Standard is two-tone; on any other fighter, or another look, it is ignored', () => {
  assert.deepEqual(look('2:puppet:1:0::bonus-ex01'), { body:'puppet', outfit:'1', gear:null, fill:[100,210,255], outline:[255,201,60], hat:false });
  assert.deepEqual(look('2:puppet:1:1:pirate-hat:bonus-ex01'), { body:'puppet', outfit:'1', gear:'pirate-hat', fill:[100,210,255], outline:[255,201,60], hat:true });
  assert.deepEqual(look('2:puppet-oni:1:1::bonus-ex01'), { body:'puppet-oni', outfit:'1', gear:null, fill:[90,40,120], outline:null, hat:false });
  assert.deepEqual(look('2:puppet:1:1::bonus-zz99'), { body:'puppet', outfit:'1', gear:null, fill:[124,242,166], outline:null, hat:false });
});

test('empty, garbage, unknown fighter, bad shapes and no art draw the blue Standard default', () => {
  for (const raw of [null, undefined, 42, '', 'garbage', '1:puppet-ghost:1:0', '3:puppet:1:0',
                     '2:puppet:1:0', '1:puppet:1:0::bonus-ex01', '1:Puppet:1:0', '<b>x</b>',
                     'x'.repeat(225)]) {
    assert.deepEqual(look(raw), DEFAULT, String(raw));
  }
  assert.deepEqual(JSON.parse(JSON.stringify(context.avatarLook('1:puppet-oni:1:0', null))), DEFAULT);
});

test('outfit 2 draws its own colours and gear; an outfit without art, or a bonus look, is Outfit 1', () => {
  assert.deepEqual(look('1:puppet-ronin:2:1'), { body:'puppet-ronin', outfit:'2', gear:null, fill:[79,200,90], outline:null, hat:false });
  assert.deepEqual(look('1:puppet-ronin:2:0:diving-helmet'), { body:'puppet-ronin', outfit:'2', gear:'diving-helmet', fill:[131,138,234], outline:null, hat:false });
  assert.equal(look('1:puppet-ronin:2:0:knight-helmet').gear, null); // no Outfit 2 knight art in this fixture
  assert.deepEqual(look('1:puppet-ronin:1:0:knight-helmet'), { body:'puppet-ronin', outfit:'1', gear:'knight-helmet', fill:[131,138,234], outline:null, hat:false });
  assert.deepEqual(look('1:puppet-oni:2:1'), { body:'puppet-oni', outfit:'1', gear:null, fill:[90,40,120], outline:null, hat:false });
  assert.equal(look('2:puppet:2:0::bonus-ex01').outfit, '1');
});

// #7853: gear shows when this file has art for it, so newly baked hats (Ver .36) appear with no
// list in the page to update; EX01 keeps its hat.
test('any baked head gear shows, EX01 included; the first id with art wins', () => {
  assert.deepEqual(look('1:puppet:1:0:scouter-visor'), { body:'puppet', outfit:'1', gear:'scouter-visor', fill:[100,210,255], outline:null, hat:false });
  assert.deepEqual(look('2:puppet:1:0:switch-cap:bonus-ex01'), { body:'puppet', outfit:'1', gear:'switch-cap', fill:[100,210,255], outline:[255,201,60], hat:false });
  assert.equal(look('1:puppet:1:0:top-hat,scouter-visor').gear, 'scouter-visor');
  assert.equal(look('1:puppet:1:0:crash-helmet').gear, null); // no art for it in this fixture
});

// New gear recipes preserve the old body/outfit fallback even before this
// static art bundle contains a later cosmetic. They never reset to default.
test('v3 preserves fighter, outfit and known hat with bounded positional recipes', () => {
 assert.equal(look('3:puppet-ronin:2:1:diving-helmet::t2').body, 'puppet-ronin');
 assert.equal(look('3:puppet-ronin:2:1:diving-helmet::t2').outfit, '2');
 assert.equal(look('3:puppet:1:1:pirate-hat::p1').gear, 'pirate-hat');
 assert.deepEqual(look('3:puppet:1:1:pirate-hat::p1,t2'), DEFAULT);
});

const baked = JSON.parse(fs.readFileSync(__dirname + '/static/board-avatars.json', 'utf8'));
const bakedLook = raw => JSON.parse(JSON.stringify(context.avatarLook(raw, baked)));
const token = raw => { let h=2166136261; for(const c of Buffer.from(raw)) h=Math.imul(h^c,16777619)>>>0; return 't'+h.toString(16).padStart(8,'0'); };

test('baked recipes retain every fighter and Outfit 2, reserve colors and permanent skin colors', () => {
  assert.equal(Object.keys(baked.fighters).length,14);
  for(const body of Object.keys(baked.fighters)) {
    assert.equal(bakedLook(`1:${body}:2:0`).outfit,'2');
    assert.equal(bakedLook(`2:${body}:2:0::${token('moneymatch')}0`).outfit,'2');
    assert.deepEqual(bakedLook(`2:${body}:2:0::${token('moneymatch')}0`).fill,[10,209,119]);
  }
  assert.deepEqual(bakedLook('2:puppet:2:0::c0').fill,baked.recipes.reserves.puppet.c0);
  assert.equal(bakedLook('2:puppet:2:0::c0').outfit,'2');
  assert.deepEqual(bakedLook(`2:puppet-champ:2:0::${token('madhouse')}1`).fill,[255,46,62]);
});

test('head and back paints use their positional native recipes without coloring the face', () => {
  const look=bakedLook('3:puppet:2:0:pirate-hat,katana::p1,t0');
  assert.equal(look.gear,'pirate-hat'); assert.equal(look.back,'katana'); assert.equal(look.outfit,'2');
  assert.deepEqual(look.gearPaint.line,[67,217,255]);
  assert.deepEqual(look.backPaint.line,baked.recipes.gear.t0.line);
  assert.deepEqual(look.fill,baked.fighters.puppet.outfits['2'].palette[0]);
  assert.deepEqual(bakedLook('3:puppet:2:0:pirate-hat::t0').gearPaint, baked.recipes.gear.t0);
  assert.equal(bakedLook('3:puppet:2:0:pirate-hat::w0').gearPaint, undefined, 'weapon-only colors stay limited to weapons');
  assert.equal(bakedLook('3:puppet:2:0:pirate-hat::p9').gearPaint,undefined);
  for(const fighter of Object.values(baked.fighters)) for(const src of [fighter,...Object.values(fighter.outfits||{})]) {
    for(const id of ['joker-hat','madhouse-hat','pirate-hat','mind-crown']) assert(src.gear[id].length>0,id);
    assert(src.tint_masks['pirate-hat'].some(Boolean));
  }
  for(const fighter of Object.values(baked.fighters)) {
    for(const id of ['katana','greatsword','bokken']) {
      assert(fighter.back[id].length>0,id+' must render outside body draw groups');
      assert(fighter.back[id].join('').includes('var(--bm'),id+' must accept its own color');
    }
  }
});

test('unrecognized prototype-like catalog ids stay safe defaults', () => {
  assert.deepEqual(bakedLook('1:constructor:1:0'),DEFAULT);
  assert.equal(bakedLook('3:puppet:2:0:constructor::p0').gear,null);
  assert.equal(bakedLook('2:puppet:2:0::constructor').outfit,'2');
});

test('rendered SVG definitions are unique across hats, painted copies and back gear', () => {
  const markups=[];const symbols=new Map();
  const node=()=>({setAttribute(key,value){if(key==='id')symbols.set(value,this);},appendChild(){}});
  const render=vm.createContext({avatarArt:baked,document:{getElementById:id=>symbols.get(id),createElementNS:node,importNode:n=>n,body:{appendChild(){}}},DOMParser:class {parseFromString(markup){markups.push(markup);return {documentElement:{childNodes:[]}};}}});
  vm.runInContext(source.slice(start,source.indexOf('  function avatarTile',start))+'\nthis.render=avatarSymbol;',render);
  for(const back of ['katana','greatsword','bokken'])render.render('puppet','2','pirate-hat',back,true);
  render.render('puppet','2','mind-crown',null,true);
  const all=markups.join('');
  assert(!all.includes('{id}'),'all head and back placeholders must be expanded');
  const ids=[...all.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(new Set(ids).size,ids.length,'painted copies need their own clip IDs');
  for(const match of all.matchAll(/url\(#([^)]*)\)/g))assert(ids.includes(match[1]),'dangling SVG clip '+match[1]);
});


test('single-color weapon variants tint only the matching back gear', () => {
  const steel=bakedLook('3:puppet:2:0:greatsword::w0');
  assert.equal(steel.back,'greatsword');
  assert.deepEqual(steel.backPaint.line,[167,185,205]);
  assert.equal(steel.backPaint.edge,null);
  assert.equal(steel.gearPaint,undefined);
  for(const code of ['w0','w1','w2']) {
    assert(bakedLook('3:puppet:2:0:katana::'+code).backPaint);
    assert.equal(bakedLook('3:puppet:2:0:joker-hat::'+code).gearPaint,undefined);
  }
});


test('Deep Blue is one flat permanent paint on every fighter and both outfits', () => {
  assert.deepEqual(baked.recipes.skins.f000000010, {line:[46,83,183],edge:null,fill:null});
  for(const body of Object.keys(baked.fighters)) for(const outfit of ['1','2']) {
    const blue=bakedLook(`2:${body}:${outfit}:0::f000000010`);
    assert.equal(blue.body,body);
    assert.equal(blue.outfit,outfit);
    assert.deepEqual(blue.fill,[46,83,183]);
    assert.equal(blue.outline,null);
    assert.equal(blue.fillColor,undefined);
    const dressed=bakedLook(`3:${body}:${outfit}:0:knight-helmet,katana:f000000010:t0,w0`);
    assert.deepEqual(dressed.fill,[46,83,183]);
    assert.equal(dressed.gear,'knight-helmet');
    assert.equal(dressed.back,'katana');
    assert.deepEqual(dressed.backPaint.line,[167,185,205]);
  }
});

test('charcoal shoulder cat preserves both outfits, head/back gear and independent paints', () => {
  for(const body of Object.keys(baked.fighters)) for(const outfit of ['1','2']) {
    const cat=bakedLook(`1:${body}:${outfit}:0:charcoal-cat`);
    assert.equal(cat.body,body); assert.equal(cat.outfit,outfit);
    assert.equal(cat.shoulder,'charcoal-cat'); assert.equal(cat.gear,null);
    assert.equal(cat.gearPaint,undefined); assert.equal(cat.backPaint,undefined);
    const paths=baked.fighters[body].shoulder['charcoal-cat'].join('');
    for(const color of ['#14121a','#6e6878','#8fe36b','#08070c'])assert(paths.includes(color),color);
    assert(!paths.includes('var(--'),'cat is fixed paint, not a theme recipe');
  }
  const withHead=bakedLook('3:puppet:2:0:pirate-hat,charcoal-cat::p1,c');
  assert.equal(withHead.gear,'pirate-hat');
  assert.equal(withHead.shoulder,'charcoal-cat');
  assert.deepEqual(withHead.gearPaint.line,[67,217,255]);
  assert.deepEqual(withHead.fill,baked.fighters.puppet.outfits['2'].palette[0]);
  // Native b278 rule (CTReferenceCosmetics.swordlessShoulders): back swords clear charcoal-cat.
  const combined=bakedLook('3:puppet:2:0:pirate-hat,katana,charcoal-cat::p1,w0,c');
  assert.equal(combined.gear,'pirate-hat'); assert.equal(combined.back,'katana');
  assert.equal(combined.shoulder,undefined);
  assert.deepEqual(combined.gearPaint.line,[67,217,255]);
  assert.deepEqual(combined.backPaint.line,[167,185,205]);
  assert.deepEqual(combined.fill,baked.fighters.puppet.outfits['2'].palette[0]);
  assert.equal(bakedLook('1:puppet:2:0:unknown-cat').shoulder,undefined);
});

test('cat symbols stay separate, behind the body, with unique gradient IDs', () => {
 const markups=[];const symbols=new Map();
 const node=()=>({setAttribute(key,value){if(key==='id')symbols.set(value,this);},appendChild(){}});
 const render=vm.createContext({avatarArt:baked,document:{getElementById:id=>symbols.get(id),createElementNS:node,importNode:n=>n,body:{appendChild(){}}},DOMParser:class {parseFromString(markup){markups.push(markup);return {documentElement:{childNodes:[]}};}}});
 vm.runInContext(source.slice(start,source.indexOf('  function avatarTile',start))+'\nthis.render=avatarSymbol;',render);
 const bare=render.render('puppet','2','pirate-hat','katana',true);
 const cat=render.render('puppet','2','pirate-hat','katana',true,'charcoal-cat');
 assert.notEqual(bare,cat,'symbol cache must include shoulder gear');
 assert.equal(markups.length,2);
 const markup=markups[1];
 assert(markup.includes('#8fe36b')); assert(!markups[0].includes('#8fe36b'));
 assert(markup.indexOf('#8fe36b')<markup.indexOf('var(--m'),'companion precedes body draw groups');
 const all=markups.join('');assert(!all.includes('{id}'));
 const ids=[...all.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
 assert.equal(new Set(ids).size,ids.length);
 for(const match of all.matchAll(/url\(#([^)]*)\)/g))assert(ids.includes(match[1]));
});

test('complete gear and limited look above the old 64-byte cap keeps its paint', () => {
  const raw = '3:puppet-ronin:2:0:diving-helmet,greatsword,lunch-break:t123456780:r,w2,c';
  assert.ok(raw.length > 64);
  art.recipes = {skins: {t123456780: {line:[157,107,255]}}};
  const resolved = look(raw);
  assert.equal(resolved.body, 'puppet-ronin');
  assert.equal(resolved.gear, 'diving-helmet');
  assert.deepEqual(resolved.fill, [157,107,255]);
  delete art.recipes;
});

test('all 82 ReferenceGear accessories resolve across all 14 fighters and both outfits', () => {
  const ids = Object.keys(baked.accessories || {});
  assert.equal(ids.length, 82);
  for (const body of Object.keys(baked.fighters)) {
    for (const outfit of ['1', '2']) {
      for (const id of ids) {
        const acc = baked.accessories[id];
        const resolved = bakedLook(`1:${body}:${outfit}:0:${id}`);
        assert.equal(resolved.body, body);
        assert.equal(resolved.outfit, outfit);
        if (acc.slot === 'head') assert.equal(resolved.gear, id, `${body} o${outfit} ${id}`);
        if (acc.slot === 'back') assert.equal(resolved.back, id, `${body} o${outfit} ${id}`);
        if (acc.slot === 'shoulder') assert.equal(resolved.shoulder, id, `${body} o${outfit} ${id}`);
        if (acc.slot === 'hand') assert.equal(resolved.hand, id, `${body} o${outfit} ${id}`);
      }
    }
  }
});

test('live Share CT descriptors, v3 ReferenceGear tinting, and conflict rules match native', () => {
  // Live A13 banana-guard head accessory.
  const banana = bakedLook('1:puppet-heavy:1:7:banana-guard');
  assert.equal(banana.body, 'puppet-heavy');
  assert.equal(banana.gear, 'banana-guard');
  assert.equal(banana.hat, false);

  // Live v3 tinted shoulder accessory (lunch-break with Just Parry gold edge).
  const lunch = bakedLook('3:puppet:2:0:lunch-break:t2b6ce2a90:r');
  assert.equal(lunch.body, 'puppet');
  assert.equal(lunch.outfit, '2');
  assert.equal(lunch.shoulder, 'lunch-break');
  assert.deepEqual(lunch.shoulderPaint.edge, [255, 201, 60]);

  // Live multi-slot head + back + shoulder combo.
  const combo = bakedLook('1:puppet-heavy:2:8:lightning-crown,greatsword,pocket-ghost');
  assert.equal(combo.gear, 'lightning-crown');
  assert.equal(combo.back, 'greatsword');
  assert.equal(combo.shoulder, 'pocket-ghost');

  // Tintable ReferenceGear items take v3 paints per slot; artwork/fixed items keep authored colours.
  assert.deepEqual(bakedLook('3:puppet-heavy:1:7:banana-guard::l').gearPaint.edge, [255, 201, 60]);
  assert.deepEqual(bakedLook('3:puppet:1:0:trident-sword::r').backPaint.edge, [255, 201, 60]);
  assert.deepEqual(bakedLook('3:puppet:1:0:hook-glove::r').handPaint.edge, [255, 201, 60]);
  assert.equal(bakedLook('3:puppet:1:0:chef-hat::l').gearPaint, undefined);
  assert.equal(bakedLook('3:puppet:1:0:axolotl::l').shoulderPaint, undefined);
  assert.equal(bakedLook('3:puppet:1:0:pocket-ghost::l').shoulderPaint, undefined);
  assert.equal(bakedLook('3:puppet:1:0:witching-hour::l').gearPaint, undefined);

  // Native conflicts: Witching Hour suppresses shoulder; back swords suppress lunch-break and charcoal-cat.
  const witch = bakedLook('1:puppet:1:0:witching-hour,pocket-ghost');
  assert.equal(witch.gear, 'witching-hour');
  assert.equal(witch.shoulder, undefined);
  const swordLunch = bakedLook('1:puppet:1:0:katana,lunch-break');
  assert.equal(swordLunch.back, 'katana');
  assert.equal(swordLunch.shoulder, undefined);
  const tridentLunch = bakedLook('1:puppet:1:0:trident-sword,lunch-break');
  assert.equal(tridentLunch.back, 'trident-sword');
  assert.equal(tridentLunch.shoulder, undefined);
  const soloCat = bakedLook('1:puppet:1:0:charcoal-cat');
  assert.equal(soloCat.shoulder, 'charcoal-cat');
  const swordCat = bakedLook('1:puppet:1:0:katana,charcoal-cat');
  assert.equal(swordCat.back, 'katana');
  assert.equal(swordCat.shoulder, undefined);
  const tridentCat = bakedLook('1:puppet:1:0:trident-sword,charcoal-cat');
  assert.equal(tridentCat.back, 'trident-sword');
  assert.equal(tridentCat.shoulder, undefined);
});

test('ReferenceGear symbols have unique clip IDs, proper layering, and framing shifts', () => {
  const markups = [];
  const viewBoxes = new Map();
  const symbols = new Map();
  const node = () => {
    const attrs = {};
    return {
      attrs,
      setAttribute(key, value) {
        attrs[key] = value;
        if (key === 'id') symbols.set(value, this);
        if (key === 'viewBox' && attrs.id) viewBoxes.set(attrs.id, value);
      },
      appendChild() {}
    };
  };
  const render = vm.createContext({
    avatarArt: baked,
    document: { getElementById: id => symbols.get(id), createElementNS: node, importNode: n => n, body: { appendChild() {} } },
    DOMParser: class { parseFromString(markup) { markups.push(markup); return { documentElement: { childNodes: [] } }; } }
  });
  vm.runInContext(source.slice(start, source.indexOf('  function avatarTile', start)) + '\nthis.render=avatarSymbol;', render);

  const chefId = render.render('puppet', '1', 'chef-hat', null, false, null, null);
  const ghostId = render.render('puppet-heavy', '2', 'lightning-crown', 'greatsword', false, 'pocket-ghost', null);
  const witchId = render.render('puppet', '1', 'witching-hour', null, false, null, null);
  const oniO1 = render.render('puppet-oni', '1', null, null, false, 'axolotl', null);
  const oniO2 = render.render('puppet-oni', '2', null, null, false, 'axolotl', null);
  render.render('puppet', '1', 'banana-guard', 'trident-sword', false, 'lava-lamp', 'hook-glove');
  render.render('puppet-slim', '2', 'pirate-hat', null, false, 'lunch-break', null);
  const equipped = bakedLook('3:puppet:1:8:pirate-hat,scarf,hot-dog::tq,c,c');
  const equippedId = render.render(equipped.body, equipped.outfit, equipped.gear, null, true, equipped.shoulder, equipped.hand);
  const scarfMarkup = markups.at(-1);
  const hatOnlyId = render.render(equipped.body, equipped.outfit, equipped.gear, null, true, null, null);
  assert.equal(viewBoxes.get(equippedId), viewBoxes.get(hatOnlyId),
    'a scarf uses the same close-up as the hat alone');
  assert.ok(scarfMarkup.includes(baked.accessories.scarf.components[0].svg.split('<path')[1].split(' style=')[0]),
    'scarf vector is inserted in the equipped portrait');
  assert.equal(baked.accessories.scarf.components.map(c => c.id).join(','), 'scarf,scarf-rear');
  assert.equal(baked.accessories.scarf.components.map(c => c.layer).join(','), 'neck_wrap,behind');
  assert.equal(baked.fighters.puppet.parts.filter(part => part.includes('<!--neck-gear-->')).length, 1);
  assert.equal(baked.fighters.puppet.parts.filter(part => part.includes('<!--neck-wrap-->')).length, 1);
  const scarfRearPath = baked.accessories.scarf.components[1].svg.split('<path')[1].split(' style=')[0];
  const scarfFrontPath = baked.accessories.scarf.components[0].svg.split('<path')[1].split(' style=')[0];
  assert.ok(scarfMarkup.indexOf(scarfRearPath) >= 0 && scarfMarkup.indexOf(scarfRearPath) < scarfMarkup.indexOf('var(--m'),
    'scarf rear rim draws behind the body');
  assert.ok(scarfMarkup.indexOf(scarfFrontPath) > scarfMarkup.indexOf('var(--gm') && scarfMarkup.indexOf(scarfFrontPath) < scarfMarkup.lastIndexOf('var(--m'),
    'scarf front wrap draws after the head/far-arm and before the near guard arm');
  const mushroomO1 = render.render('puppet-champ', '1', 'mushroom-mode', null, false, null, null);
  const mushroomO2 = render.render('puppet-champ', '2', 'mushroom-mode', null, false, null, null);
  for (const id of [mushroomO1,mushroomO2]) {
    assert.ok(markups.some(markup => markup.includes('id="'+id+'-rainbow"')));
  }


  // Tall hat shifts viewBox y negative; right-side companion shifts viewBox x positive.
  const chefVB = viewBoxes.get(chefId).split(' ').map(Number);
  assert.ok(chefVB[1] < 0, 'tall chef-hat must shift viewBox up: ' + viewBoxes.get(chefId));
  const ghostVB = viewBoxes.get(ghostId).split(' ').map(Number);
  assert.ok(ghostVB[0] > 0, 'pocket-ghost companion must shift viewBox right: ' + viewBoxes.get(ghostId));

  // Layering: witching-hour rear sits behind body, hat+bat sit after head slots.
  assert.ok(symbols.has(witchId));
  const witchMarkup = markups[2];
  assert.ok(witchMarkup.indexOf('#CE78FF') < witchMarkup.indexOf('var(--m'), 'rear brim draws behind body');
  assert.ok(witchMarkup.lastIndexOf('#CE78FF') > witchMarkup.indexOf('var(--m'), 'front hat/bat draws over head');

  // behindBodyFrontFits moves axolotl behind on Oni Outfit 1 and in front on Oni Outfit 2.
  assert.ok(symbols.has(oniO1) && symbols.has(oniO2));
  const axoFill = baked.accessories.axolotl.components[0].svg.match(/fill="(#[0-9A-F]{6})"/)[1];
  const axoO1 = markups[3], axoO2 = markups[4];
  assert.ok(axoO1.indexOf(axoFill) >= 0 && axoO1.indexOf(axoFill) < axoO1.indexOf('var(--m'), 'axolotl draws behind body on Oni o1');
  assert.ok(axoO2.indexOf(axoFill) > axoO2.lastIndexOf('var(--m'), 'axolotl draws in front on Oni o2');

  const lunchMarkup = markups[6];
  const lunchArt = lunchMarkup.indexOf('var(--rs');
  assert.ok(lunchArt > lunchMarkup.lastIndexOf('var(--m'), 'Lunch Break draws over the fighter and hat');

  const all = markups.join('');
  assert.ok(!all.includes('{id}'), 'no unexpanded {id} placeholders');
  const ids = [...all.matchAll(/\bid="([^"]+)"/g)].map(m => m[1]);
  assert.equal(new Set(ids).size, ids.length, 'all SVG clip IDs must be unique');
  for (const match of all.matchAll(/url\(#([^)]*)\)/g)) {
    assert.ok(ids.includes(match[1]), 'dangling SVG url(#' + match[1] + ')');
  }
});

test('standard theme paint stays visible with scarf and hot dog', () => {
  const look = bakedLook('3:puppet:1:8:pirate-hat,scarf,hot-dog::tq,c,c');
  assert.equal(look.gear, 'pirate-hat');
  assert.equal(look.shoulder, 'scarf');
  assert.equal(look.hand, 'hot-dog');
  assert.deepEqual(look.gearPaint, baked.recipes.gear.tq);
});

test('Mushroom Mode supports all native paints and its authored base on both outfits', () => {
  const allowed = baked.recipes.allowedGear['mushroom-mode'];
  const paints = baked.recipes.mappedGear['mushroom-mode'];
  assert.deepEqual(Object.keys(paints).sort(), allowed.filter(code => code !== 'c').sort());
  assert.equal(Object.keys(paints).length, 47);
  assert.deepEqual(paints.td.outline, [255,60,120]);
  assert.deepEqual(paints.td.detail, [80,220,255]);
  for (const outfit of ['1','2']) {
    for (const code of Object.keys(paints)) {
      const look = bakedLook(`3:puppet-champ:${outfit}:0:mushroom-mode::${code}`);
      assert.deepEqual(look.mappedGearPaint, paints[code], code);
      assert.equal(look.outfit, outfit);
    }
    assert.equal(bakedLook(`3:puppet-champ:${outfit}:0:mushroom-mode::c`).mappedGearPaint, undefined);
  }
  for (const layer of baked.accessories['mushroom-mode'].components) {
    for (const color of ['outline','detail','highlight','key']) assert.ok(layer.svg.includes('--rh-'+color));
  }
});

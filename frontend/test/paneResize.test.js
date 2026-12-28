import assert from 'node:assert/strict';
import test from 'node:test';
import { resizePane } from '../src/lib/paneResize.js';

function setup(extra={}) {
  const owner = new EventTarget();
  const node = new EventTarget();
  const changes = [];
  let captured = null;
  const root = {dataset:{}};
  Object.assign(node,{
    ownerDocument:{defaultView:owner,documentElement:root}, dataset:{},
    setPointerCapture(id) { captured = id; },
    hasPointerCapture(id) { return captured === id; },
    releasePointerCapture() { captured = null; }
  });
  const opts = {value:260,min:200,max:420,reset:260,set:value=>changes.push(value),...extra};
  const action = resizePane(node,opts);
  function fire(type,clientX=322,more={}) {
    const e = Object.assign(new Event(type,{cancelable:true}),{
      pointerId:7,button:0,buttons:1,isPrimary:true,clientX,clientY:340,...more
    });
    (type === 'blur' ? owner : node).dispatchEvent(e);
    return e;
  }
  return {action,fire,node,root,changes,opts,captured:()=>captured};
}

test('左栏按住轻微移动不改变宽度，导航栏与外边距不计入拖动量',()=>{
  const {fire,changes,captured,root} = setup();
  fire('pointerdown');
  fire('pointermove',323,{clientY:550});
  fire('pointerup',323);
  assert.deepEqual(changes,[]);
  assert.equal(captured(),null);
  fire('pointerdown');
  fire('pointermove',342);
  fire('pointermove',900);
  fire('pointermove',0);
  assert.deepEqual(changes,[280,420,200]);
  assert.equal(root.dataset.paneResize,'x');
  fire('pointerup',0);
  assert.equal(root.dataset.paneResize,undefined);
});

test('右侧从可见宽度反向拖动，上下分隔按可用高度换算',()=>{
  const right=setup({reverse:true,value:420,measure:()=>310});
  right.fire('pointerdown',813);
  right.fire('pointermove',843);
  assert.deepEqual(right.changes,[280]);
  right.action.destroy();
  const y=setup({axis:'y',value:58,min:30,max:75,pixelsPerUnit:5});
  y.fire('pointerdown');
  y.fire('pointermove',0,{clientY:365});
  assert.deepEqual(y.changes,[63]);
});

test('取消、失焦、失去捕获和销毁后不继续修改面板',()=>{
  for (const reason of ['pointercancel','blur','lostpointercapture','destroy']) {
    const {action,fire,changes,root,captured}=setup();
    fire('pointerdown');
    fire('pointermove',345);
    if (reason === 'destroy') action.destroy();
    else fire(reason);
    fire('pointermove',380);
    assert.deepEqual(changes,[283]);
    assert.equal(root.dataset.paneResize,undefined);
    assert.equal(captured(),null);
  }
});

test('忽略非主键、其他指针和禁用状态，支持键盘微调与复位',()=>{
  const {action,opts,fire,changes}=setup({value:315});
  fire('pointerdown',322,{button:2});
  fire('pointermove',365);
  fire('pointerdown');
  fire('pointermove',400,{pointerId:10});
  fire('pointerup');
  fire('keydown',0,{key:'ArrowRight'});
  fire('keydown',0,{key:'Enter'});
  fire('dblclick');
  action.update({...opts,disabled:true});
  fire('dblclick');
  fire('pointerdown');
  fire('pointermove',380);
  assert.deepEqual(changes,[325,260,260]);
});

test('双击和键盘恢复自适应高度，不固定成最小值',()=>{
  const {fire,changes}=setup({axis:'y',value:310,min:100,max:1200,reset:null});
  fire('dblclick');
  fire('keydown',0,{key:'Home'});
  assert.deepEqual(changes,[null,null]);
});

test('窄窗口的临时拖动限制不会覆盖双击恢复的默认宽度',()=>{
  const {fire,changes}=setup({
    value:350, min:320, max:720, reset:420,
    set:value=>changes.push(Math.min(360,value)),
    onReset:value=>changes.push(value)
  });
  fire('pointerdown');
  fire('pointermove',450);
  fire('pointerup');
  fire('dblclick');
  assert.deepEqual(changes,[360,420]);
});

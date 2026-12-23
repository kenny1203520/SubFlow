<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import BaseDropdown from './BaseDropdown.vue'
import { useI18n } from '../i18n'

export type ComboboxOption = string | { value:string; label:string; searchText?:string }
const props = withDefaults(defineProps<{ modelValue:string; options:ComboboxOption[]; label:string; placeholder?:string; help?:string; error?:string; required?:boolean; allowCreate?:boolean; hideLabel?:boolean }>(), { placeholder:'', allowCreate:true })
const emit = defineEmits<{ 'update:modelValue':[value:string] }>()
const { tr } = useI18n()
const open=ref(false),search=ref(''),input=ref<HTMLInputElement|null>(null)
const uid=useId(), inputId=`base-combobox-${uid}`,labelId=`${inputId}-label`,searchInputId=`${inputId}-search`,listId=`${inputId}-list`,helpId=`${inputId}-help`,errorId=`${inputId}-error`
const describedBy=computed(()=>[props.help?helpId:'',props.error?errorId:''].filter(Boolean).join(' ')||undefined)
const normalized=computed(()=>props.options.map(option=>typeof option==='string'?{value:option,label:option,searchText:option}:{...option,searchText:option.searchText||`${option.label} ${option.value}`}))
const selected=computed(()=>normalized.value.find(option=>option.value===props.modelValue))
const filtered=computed(()=>{const query=search.value.trim().toLocaleLowerCase();return !query?normalized.value:normalized.value.filter(option=>option.searchText.toLocaleLowerCase().includes(query))})
// Every row of the listbox, the "+ create" row included, so the keyboard and
// the pointer pick from the same list.
const items=computed(()=>{const value=search.value.trim();const create=props.allowCreate&&value&&!normalized.value.some(option=>option.value===value);return [...filtered.value.map(option=>({value:option.value,label:option.label,create:false})),...(create?[{value,label:`+ ${value}`,create:true}]:[])]})
// Focus stays in the search box; `active` is the option aria-activedescendant points at.
const active=ref(-1)
const optionId=(index:number)=>`${listId}-${index}`
const activeId=computed(()=>active.value>=0&&active.value<items.value.length?optionId(active.value):undefined)
watch(search,()=>{active.value=props.allowCreate||!items.value.length?-1:0},{flush:'sync'})
watch(active,index=>{if(index>=0)nextTick(()=>document.getElementById(optionId(index))?.scrollIntoView?.({block:'nearest'}))})
function opened(){search.value='';active.value=Math.max(0,items.value.findIndex(item=>item.value===props.modelValue));nextTick(()=>input.value?.focus())}
function choose(value:string,close:()=>void){emit('update:modelValue',value);search.value='';close()}
function commit(close:()=>void){const value=search.value.trim();if(props.allowCreate&&value)choose(value,close)}
function onKeydown(event:KeyboardEvent,close:()=>void){
  const last=items.value.length-1
  const moves:Record<string,number>={ArrowDown:Math.min(active.value+1,last),ArrowUp:Math.max(active.value-1,0),Home:0,End:last}
  const next=moves[event.key]
  if(next!==undefined){event.preventDefault();active.value=next;return}
  if(event.key!=='Enter')return
  event.preventDefault()
  const item=items.value[active.value]
  if(item)choose(item.value,close);else commit(close)
}
</script>
<template>
  <div class="base-combobox">
    <span :id="labelId" class="combobox-label" :class="{ 'visually-hidden': hideLabel }">{{label}}<span v-if="required" aria-hidden="true"> *</span></span>
    <BaseDropdown v-model="open" :panel-label="label" panel-role="dialog" mobile-sheet @opened="opened">
      <template #trigger="{toggle}"><button :id="inputId" type="button" class="combobox-trigger" :aria-labelledby="labelId" :aria-expanded="open" :aria-invalid="!!error" :aria-required="required||undefined" :aria-describedby="describedBy" aria-haspopup="listbox" @click="toggle"><span>{{selected?.label||placeholder||label}}</span><span aria-hidden="true">⌄</span></button></template>
      <template #default="{close}"><div class="combobox-menu"><label class="sr-only" :for="searchInputId">{{tr('search')}}</label><input :id="searchInputId" ref="input" v-model="search" role="combobox" aria-autocomplete="list" aria-expanded="true" :aria-controls="listId" :aria-activedescendant="activeId" :placeholder="tr('search')" @keydown="onKeydown($event,close)"><div :id="listId" class="combobox-options" role="listbox" :aria-labelledby="labelId"><button v-for="(item,index) in items" :id="optionId(index)" :key="`${item.create}-${item.value}`" type="button" tabindex="-1" role="option" class="combobox-option" :class="{selected:item.value===modelValue,active:index===active,create:item.create}" :aria-selected="item.value===modelValue" @click="choose(item.value,close)" @pointermove="active=index">{{item.label}}</button></div><p v-if="!filtered.length&&!allowCreate" class="empty-inline">{{tr('notFound')}}</p></div></template>
    </BaseDropdown>
    <small v-if="help" :id="helpId" class="combobox-help">{{help}}</small><small v-if="error" :id="errorId" class="combobox-error">{{error}}</small>
  </div>
</template>
<style scoped>.base-combobox{display:grid;gap:6px;position:relative;width:100%}.combobox-label{color:var(--ink);font-size:13px;font-weight:750}.combobox-label.visually-hidden{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0}.combobox-trigger{display:flex;align-items:center;justify-content:space-between;gap:12px;width:100%;min-height:44px;padding:10px 12px;border:1px solid var(--line-strong);border-radius:10px;background:var(--surface-soft);color:var(--ink);text-align:left}.combobox-trigger:focus-visible{outline:2px solid var(--brand);outline-offset:2px}.combobox-menu{display:grid;gap:4px;max-height:var(--dropdown-available-height,min(420px,55vh));padding:8px;overflow-y:auto;overscroll-behavior:contain;min-width:min(18rem,calc(100vw - 2rem))}.combobox-menu>input{position:sticky;z-index:1;top:-8px;background:var(--surface)}.combobox-option{width:100%;padding:9px 10px;border-radius:9px;background:transparent;color:var(--ink);text-align:left}.combobox-options{display:grid;gap:4px}.combobox-option:hover,.combobox-option.selected,.combobox-option.active{background:var(--brand-soft);color:var(--brand)}.combobox-option.active{outline:2px solid var(--brand);outline-offset:-2px}.combobox-option.create{font-weight:750}.combobox-help{color:var(--muted);font-size:12px;line-height:1.45}.combobox-error{color:var(--danger);font-size:12px;line-height:1.45}</style>

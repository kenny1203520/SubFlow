<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, useId } from 'vue'
import { useWorkspaceStore } from '../stores/workspace'
import BaseInput from '../components/BaseInput.vue'
import BaseCombobox from '../components/BaseCombobox.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { useI18n } from '../i18n'
import { localizeError } from '../api/errorMessage'
import type { AccessRole } from '../api/types'
import { roleLabel } from '../role'

const workspace=useWorkspaceStore(),{tr,trMaybe}=useI18n()
const editing=ref<AccessRole|undefined>(), removing=ref<AccessRole|undefined>()
const form=reactive({name:'',category:'',permissions:[] as string[]})
const loading=ref(false), loadError=ref(''), saving=ref(false), saveError=ref(''), nameError=ref(''), removeError=ref('')
const fieldId = useId(), nameId = `${fieldId}-name`
const editor=ref<HTMLElement>()
const permissionOptions=['group.view','group.settings.manage','group.members.manage','group.roles.manage','group.audit.read','ledger.expenses.read','ledger.expenses.write','ledger.records.historical_write','ledger.expenses.delete','ledger.incomes.read','ledger.incomes.write','ledger.incomes.delete','ledger.subscriptions.read','ledger.subscriptions.write','ledger.subscriptions.delete','ledger.settlements.read','ledger.settlements.create','ledger.settlements.update','ledger.settlements.delete','ledger.settlements.manage','ledger.attachments.read','ledger.attachments.upload','ledger.attachments.delete','ledger.share.manage','categories.manage']
const roleCategories=computed(()=>[...new Set(workspace.groupRoles.map(role=>role.category).filter(Boolean))])
const grouped=computed(()=>{const values=new Map<string,AccessRole[]>();for(const role of workspace.groupRoles){const key=role.category||tr('ungroupedRoles');values.set(key,[...(values.get(key)||[]),role])}return values})
const permissionKey=(prefix:'permission_'|'permissionDesc_',permission:string)=>trMaybe(prefix+permission.replaceAll('.','_'))
function canManage(){return workspace.groupPermissions.includes('group.roles.manage')}
async function load(){loading.value=true;loadError.value='';try{await workspace.loadGroupRoles()}catch(reason){loadError.value=localizeError(reason,tr,'rolesLoadFailed')}finally{loading.value=false}}
async function open(role?:AccessRole){
  editing.value=role??{id:'',scope:'group',groupId:'',name:'',category:'',key:'',permissions:[],protected:false,createdAt:'',updatedAt:''}
  Object.assign(form,{name:role?.name||'',category:role?.category||'',permissions:[...(role?.permissions||[])]})
  saveError.value='';nameError.value=''
  await nextTick()
  editor.value?.scrollIntoView?.({block:'nearest'})
  document.getElementById(nameId)?.focus()
}
function toggle(permission:string){form.permissions=form.permissions.includes(permission)?form.permissions.filter(value=>value!==permission):[...form.permissions,permission]}
async function save(){
  if(saving.value)return
  saveError.value=''
  nameError.value=form.name.trim()?'':tr('roleNameRequired')
  if(nameError.value){document.getElementById(nameId)?.focus();return}
  saving.value=true
  // The editor closes only after the server accepted the role, so a failed save keeps the user's edits.
  try{
    const input={name:form.name.trim(),category:form.category,permissions:form.permissions}
    if(editing.value?.id)await workspace.updateGroupRole(editing.value.id,input);else await workspace.createGroupRole(input)
    editing.value=undefined
  }catch(reason){saveError.value=localizeError(reason,tr)}finally{saving.value=false}
}
async function remove(){if(!removing.value)return;removeError.value='';try{await workspace.deleteGroupRole(removing.value.id);removing.value=undefined}catch(reason){removeError.value=localizeError(reason,tr)}}
function askRemove(role:AccessRole){removeError.value='';removing.value=role}
onMounted(()=>void load())
</script>
<template><section class="page"><div class="page-heading"><div><p class="eyebrow">{{tr('roleManagement')}}</p><h1>{{tr('roleManagement')}}</h1><p>{{tr('groupRoleManagementDesc')}}</p></div><button v-if="canManage()" class="primary" @click="open()" type="button">{{tr('createRole')}}</button></div><p v-if="loading&&!workspace.groupRoles.length" class="empty-inline" role="status">{{tr('loading')}}</p><p v-else-if="loadError" class="notice danger role-load-error" role="alert">{{loadError}} <button type="button" @click="load">{{tr('retry')}}</button></p><section v-for="[category,roles] in grouped" :key="category" class="card role-group"><h2>{{category}}</h2><article v-for="role in roles" :key="role.id" class="data-row role-row"><div class="grow"><strong>{{roleLabel(role,tr)}}</strong><small>{{role.permissions.map(value=>permissionKey('permission_',value)).join(' · ')||tr('noPermissions')}}</small></div><span v-if="role.protected" class="pill">{{tr('protectedRole')}}</span><button v-if="canManage()&&!role.protected" class="ghost" @click="open(role)" type="button">{{tr('edit')}}</button><button v-if="canManage()&&!role.protected" class="ghost danger-text" @click="askRemove(role)" type="button">{{tr('delete')}}</button></article></section><section v-if="editing" ref="editor" class="card role-editor" :aria-labelledby="`${fieldId}-editor-title`"><div class="form-section"><h2 :id="`${fieldId}-editor-title`">{{editing.id?tr('editRole'):tr('createRole')}}</h2><BaseInput :id="nameId" v-model="form.name" :label="tr('roleName')" :error="nameError" required/><BaseCombobox v-model="form.category" :options="roleCategories" :label="tr('roleGroup')" :placeholder="tr('ungroupedRoles')" :help="tr('roleGroupHelp')"/></div><fieldset class="permission-options form-section"><legend>{{tr('permissions')}}</legend><label :for="`${fieldId}-1-${permission}`" v-for="permission in permissionOptions" :key="permission" class="permission-option"><input :id="`${fieldId}-1-${permission}`" type="checkbox" :checked="form.permissions.includes(permission)" @change="toggle(permission)"><span><strong>{{permissionKey('permission_',permission)}}</strong><small>{{permissionKey('permissionDesc_',permission)}}</small></span></label></fieldset><p v-if="saveError" class="form-error" role="alert">{{saveError}}</p><div class="form-actions"><button class="primary" :disabled="!workspace.online||saving" :title="workspace.online?'':tr('offlineActionDisabled')" @click="save" type="button">{{saving?tr('processing'):tr('saveChanges')}}</button><button class="ghost" :disabled="saving" @click="editing=undefined" type="button">{{tr('cancel')}}</button></div></section><p v-if="!loading&&!loadError&&!workspace.groupRoles.length" class="empty-inline">{{tr('noRoles')}}</p><ConfirmDialog :open="!!removing" :title="tr('deleteRoleConfirm',{name:removing?roleLabel(removing,tr):''})" :error="removeError" danger @cancel="removing=undefined" @confirm="remove"/></section></template>
<style scoped>.role-group{display:grid;gap:12px}.role-row{align-items:flex-start}.role-row small{display:block;line-height:1.5}.role-editor{display:grid;gap:24px;margin-top:24px}.form-section{display:grid;gap:14px}.role-editor .permission-options{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin:0;padding:14px;border:1px solid var(--line);border-radius:12px}.permission-options legend{padding:0 5px;color:var(--muted);font-size:12px;font-weight:800}.permission-option{display:flex;align-items:flex-start;gap:8px;min-height:58px;padding:7px 8px;border-radius:8px;background:var(--surface-soft);font-size:12px;font-weight:650}.permission-option input[type=checkbox]{width:16px;height:16px;flex:0 0 auto;margin:0;accent-color:var(--brand)}.form-actions{display:flex;gap:10px;flex-wrap:wrap}.role-load-error{margin:0 0 16px}@media(max-width:720px){.role-editor .permission-options{grid-template-columns:1fr}}@media(max-width:620px){.role-row{grid-template-columns:1fr}.role-row .ghost{width:100%}}</style>

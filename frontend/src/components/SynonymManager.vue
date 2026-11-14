<script setup lang="ts">
import {computed,ref} from 'vue';
import {api} from '../api';
const props=defineProps<{fragmentId:string;languagePair:string}>();
const emit=defineEmits<{changed:[]}>();
type Candidate={id:string;translation:string;canonicalId:string|null;votes:number};
const opened=ref(false),busy=ref(false),message=ref(''),source=ref(''),target=ref(''),newText=ref('');
const items=ref<Candidate[]>([]);
const roots=computed(()=>items.value.filter(c=>!c.canonicalId));
async function load(){items.value=await api(`/fragments/${props.fragmentId}/candidates?langPair=${encodeURIComponent(props.languagePair)}`);}
async function open(){busy.value=true;message.value='';try{await load();opened.value=!opened.value;}catch(e){message.value=e instanceof Error?e.message:'Ошибка загрузки';}finally{busy.value=false;}}
async function merge(){
 if(!target.value)return;busy.value=true;message.value='';
 try{
  let candidateId=source.value;
  if(newText.value.trim()){
   const created=await api<{id:string}>(`/fragments/${props.fragmentId}/candidates`,'POST',{translation:newText.value.trim(),languagePair:props.languagePair});
   await load();const existing=items.value.find(c=>c.id===created.id);candidateId=existing?.canonicalId||created.id;
  }
  if(!candidateId)throw new Error('Выберите вариант или введите синоним');
  if(candidateId!==target.value)await api(`/fragments/${props.fragmentId}/equivalences`,'POST',{candidateId,canonicalId:target.value});
  source.value='';target.value='';newText.value='';await load();emit('changed');message.value='Синонимы объединены';
 }catch(e){message.value=e instanceof Error?e.message:'Не удалось объединить';}finally{busy.value=false;}
}
</script>
<template>
 <div class="synonym-manager">
  <button class="btn btn-small btn-outline" :disabled="busy" @click="open">{{ opened?'Скрыть синонимы':'Управление синонимами' }}</button>
  <div v-if="opened" class="synonym-panel">
   <h4>Группы равнозначных переводов</h4>
   <div v-for="root in roots" :key="root.id" class="synonym-group"><strong>{{ root.translation }}</strong><span v-for="alias in items.filter(c=>c.canonicalId===root.id)" :key="alias.id" class="pill">{{ alias.translation }}</span></div>
   <form class="stack-form" @submit.prevent="merge">
    <label>Основной вариант<select v-model="target" @change="source=''" required><option value="">Выберите основной перевод</option><option v-for="root in roots" :key="root.id" :value="root.id">{{ root.translation }}</option></select></label>
    <label>Объединить вариант<select v-model="source" :disabled="!target || !!newText.trim()"><option value="">Выберите вариант</option><option v-for="root in roots.filter(c=>c.id!==target)" :key="root.id" :value="root.id">{{ root.translation }}</option></select></label>
    <label>Добавить синоним<input v-model="newText" @input="source=''" :disabled="!target" maxlength="2000" placeholder="Равнозначный перевод"/></label>
    <button class="btn btn-primary" :disabled="busy || !target || (!source && !newText.trim())">Подтвердить равнозначность</button>
   </form>
  </div>
  <p v-if="message" role="status">{{ message }}</p>
 </div>
</template>

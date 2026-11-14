<script setup lang="ts">
import { ref,onBeforeUnmount } from "vue";
import { API } from "../api";
const emit=defineEmits<{imported:[]}>();
const title=ref(""),transcript=ref(""),rights=ref(false),file=ref<File|null>(null),busy=ref(false),transcribing=ref(false),message=ref(""),audioURL=ref("");
let transcriptionController:AbortController|undefined;
function changeFile(event:Event){
 transcriptionController?.abort();
 if(audioURL.value)URL.revokeObjectURL(audioURL.value);
 file.value=(event.target as HTMLInputElement).files?.[0]||null;
 audioURL.value=file.value?URL.createObjectURL(file.value):"";
 transcript.value="";message.value="";
}
onBeforeUnmount(()=>{transcriptionController?.abort();if(audioURL.value)URL.revokeObjectURL(audioURL.value)});
async function transcribe(){
 if(!file.value||!rights.value)return;
 if(file.value.size>20*1024*1024){message.value="Аудио должно быть до 20 МБ";return;}
 transcribing.value=true;message.value="";
 const selectedFile=file.value;
 transcriptionController=new AbortController();
 try{
  const body=new FormData();body.append("audio",selectedFile);body.append("sourceLang","ba");body.append("rightsConfirmed","true");body.append("aiConsent","true");
  const response=await fetch(`${API}/admin/audio/transcribe`,{method:"POST",headers:{Authorization:`Bearer ${localStorage.getItem("bashkir_token")||""}`},body,signal:transcriptionController.signal});
  const result=await response.json();if(!response.ok)throw new Error(result.error?.message||"Не удалось расшифровать аудио");
  if(file.value===selectedFile){transcript.value=result.transcript;message.value="Расшифровка готова. Проверьте текст и таймкоды, затем создайте отрезки.";}
 }catch(e){if(!(e instanceof Error&&e.name==="AbortError"))message.value=e instanceof Error?e.message:"Ошибка распознавания";}
 finally{transcribing.value=false;}
}
async function submit(){
 if(transcribing.value)return;busy.value=true;message.value="";
 try{
  const body=new FormData();
  for(const [key,value]of Object.entries({title:title.value,sourceLang:"ba",transcript:transcript.value,rightsConfirmed:String(rights.value)}))body.append(key,value);
  if(file.value)body.append("audio",file.value);
  const response=await fetch(`${API}/admin/audio/import`,{method:"POST",headers:{Authorization:`Bearer ${localStorage.getItem("bashkir_token")||""}`},body});
  const result=await response.json();if(!response.ok)throw new Error(result.error?.message||"Не удалось загрузить аудио");
  message.value=`Создано отрезков: ${result.fragmentsCreated}. Подготовьте переводы в списке черновиков.`;emit("imported");
 }catch(e){message.value=e instanceof Error?e.message:"Ошибка загрузки";}finally{busy.value=false;}
}
</script>
<template>
 <section class="card section-card">
  <h3>Аудиоматериалы</h3>
  <form class="stack-form" @submit.prevent="submit">
   <label>Название<input v-model="title" required maxlength="200" :disabled="busy"/></label>
   <label>Аудио MP3, WAV или OGG (до 20 МБ)<input type="file" accept="audio/mpeg,audio/wav,audio/ogg,.mp3,.wav,.ogg" required :disabled="busy||transcribing" @change="changeFile"/></label>
   <audio v-if="audioURL" :src="audioURL" controls preload="metadata"/>
   <label><input v-model="rights" type="checkbox" required :disabled="busy||transcribing"/> Есть право использовать аудио и расшифровку; разрешаю передачу аудио в Gemini для распознавания</label>
   <button type="button" class="btn btn-outline" :disabled="!file||!rights||busy||transcribing" @click="transcribe">{{ transcribing ? "Расшифровываем аудио…" : "Расшифровать аудио" }}</button>
   <p v-if="transcribing" role="status">Обрабатываем запись. Это может занять до двух минут.</p>
   <label>Расшифровка WebVTT с таймкодами<textarea v-model="transcript" required rows="8" :disabled="busy||transcribing" placeholder="Нажмите «Расшифровать аудио» или вставьте готовый WebVTT"/></label>
   <button class="btn btn-primary" :disabled="busy||transcribing||!transcript.trim()">{{ busy ? "Загрузка…" : "Создать отрезки" }}</button>
   <p v-if="message" role="status">{{ message }}</p>
  </form>
 </section>
</template>
